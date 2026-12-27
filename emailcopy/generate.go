// Package emailcopy turns a brief into on-brand email copy using Claude.
package emailcopy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

const (
	model     = "claude-opus-5-6"
	maxTokens = 64000
)

// ErrNoBrand means there is no brand material to write from.
var ErrNoBrand = errors.New("no brand material found")

var errSchema = errors.New("the model's output did not match the expected format")

// Email is one finished email.
type Email struct {
	Name         string   `json:"name"`
	SendTiming   string   `json:"send_timing"`
	SubjectLines []string `json:"subject_lines"`
	PreviewText  string   `json:"preview_text"`
	Body         string   `json:"body"`
	CTALabel     string   `json:"cta_label"`
	CTAURL       string   `json:"cta_url"`
}

// Copy is the result for one brief: a single email or a sequence.
type Copy struct {
	Type          Type     `json:"type"`
	Emails        []Email  `json:"emails"`
	OpenQuestions []string `json:"open_questions"`
	Warnings      []string `json:"warnings"` // found by Check, not by the model
}

// Request is one brief to write copy for.
type Request struct {
	Brief string
	Type  Type
	Brand Brand
	// AllowNoBrand permits neutral copy when Brand has no voice material.
	AllowNoBrand bool
}

// Generator writes copy. Create one with New.
type Generator struct {
	client anthropic.Client
}

// New returns a Generator. With no options, credentials come from the
// environment or from an `ant auth login` profile.
func New(opts ...option.RequestOption) *Generator {
	return &Generator{client: anthropic.NewClient(opts...)}
}

// Generate writes the copy for one brief and checks it.
func (g *Generator) Generate(ctx context.Context, req Request) (*Copy, error) {
	if strings.TrimSpace(req.Brief) == "" {
		return nil, errors.New("the brief is empty")
	}
	if !req.Brand.HasVoice() && !req.AllowNoBrand {
		return nil, ErrNoBrand
	}

	params := newParams(copyInstructions, req.Brand, briefPrompt(req.Brief, req.Type))
	params.OutputConfig.Format = anthropic.BetaJSONOutputFormatParam{Schema: copySchema}

	// A schema failure is a completed response, so the SDK does not retry it.
	// Sending the same request again can succeed.
	texts, err := g.send(ctx, params)
	if errors.Is(err, errSchema) {
		texts, err = g.send(ctx, params)
	}
	if err != nil {
		return nil, err
	}
	result, err := parseCopy(texts)
	if err != nil {
		return nil, err
	}
	result.Warnings = Check(result, req.Brand)
	return result, nil
}

// DraftGuide drafts a voice guide from the brand's past emails and web copy,
// for a person to review.
func (g *Generator) DraftGuide(ctx context.Context, b Brand) (string, error) {
	if !b.HasSamples() {
		return "", ErrNoBrand
	}
	texts, err := g.send(ctx, newParams(guideInstructions, b, "Write the brand voice guide."))
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(strings.Join(texts, "")), nil
}

func newParams(instructions string, b Brand, user string) anthropic.BetaMessageNewParams {
	return anthropic.BetaMessageNewParams{
		Model:     model,
		MaxTokens: maxTokens,
		System: []anthropic.BetaTextBlockParam{
			{Text: instructions},
			// The brand material is the same for every brief, so cache up to here.
			{Text: brandPrompt(b), CacheControl: anthropic.NewBetaCacheControlEphemeralParam()},
		},
		Messages:     []anthropic.BetaMessageParam{anthropic.NewBetaUserMessage(anthropic.NewBetaTextBlock(user))},
		OutputConfig: anthropic.BetaOutputConfigParam{Effort: anthropic.BetaOutputConfigEffortMedium},
		// If a safety classifier declines the request, retry it on the model
		// Anthropic recommends for that case instead of failing.
		Fallbacks: anthropic.BetaFallbacksParamOfDefault(),
		Betas:     []anthropic.AnthropicBeta{anthropic.AnthropicBetaServerSideFallback2026_07_01},
	}
}

// send streams one request and returns its text blocks.
func (g *Generator) send(ctx context.Context, params anthropic.BetaMessageNewParams) ([]string, error) {
	stream := g.client.Beta.Messages.NewStreaming(ctx, params)
	defer stream.Close()
	var msg anthropic.BetaMessage
	for stream.Next() {
		if err := msg.Accumulate(stream.Current()); err != nil {
			return nil, fmt.Errorf("reading the response: %w", err)
		}
	}
	if err := stream.Err(); err != nil {
		return nil, describe(err)
	}

	switch msg.StopReason {
	case anthropic.BetaStopReasonEndTurn:
	case anthropic.BetaStopReasonSchemaEnforcementFailed:
		return nil, errSchema
	case anthropic.BetaStopReasonRefusal:
		return nil, fmt.Errorf("the request was declined (category %q): %s", msg.StopDetails.Category, msg.StopDetails.Explanation)
	case anthropic.BetaStopReasonMaxTokens:
		return nil, errors.New("the response was cut off at the output limit; ask for fewer emails in one brief")
	case anthropic.BetaStopReasonModelContextWindowExceeded:
		return nil, errors.New("the brand material and brief are too long for the model; remove some samples")
	default:
		return nil, fmt.Errorf("the response ended early (stop reason %q)", msg.StopReason)
	}

	var texts []string
	for _, block := range msg.Content {
		if t, ok := block.AsAny().(anthropic.BetaTextBlock); ok {
			texts = append(texts, t.Text)
		}
	}
	if len(texts) == 0 {
		return nil, errors.New("the response contained no text")
	}
	return texts, nil
}

// parseCopy reads the JSON from the last text block. If a fallback model took
// over partway through, the JSON may be spread over all of them instead.
func parseCopy(texts []string) (*Copy, error) {
	var c Copy
	err := json.Unmarshal([]byte(texts[len(texts)-1]), &c)
	if err != nil && len(texts) > 1 {
		c = Copy{}
		err = json.Unmarshal([]byte(strings.Join(texts, "")), &c)
	}
	if err != nil {
		return nil, fmt.Errorf("%w: %v", errSchema, err)
	}
	if len(c.Emails) == 0 {
		return nil, errors.New("the model returned no emails; check that the brief describes one")
	}
	return &c, nil
}

func describe(err error) error {
	var apiErr *anthropic.Error
	if !errors.As(err, &apiErr) {
		return fmt.Errorf("calling the Claude API: %w", err)
	}
	switch apiErr.StatusCode {
	case 401:
		return fmt.Errorf("the Claude API rejected the credentials: %w", err)
	case 429:
		return fmt.Errorf("rate or spend limit reached, even after retries: %w", err)
	default:
		return fmt.Errorf("the Claude API returned an error: %w", err)
	}
}
