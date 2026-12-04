package model

import (
	"fmt"
	"math"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/billing_setting"
	"github.com/shopspring/decimal"
)

// BuildUpstreamBillingExpression transcribes an upstream price candidate into a
// self-contained billing expression. It never fills missing numeric fields from
// local defaults: a candidate that cannot be represented without a local
// assumption is reported as unsupported instead.
func BuildUpstreamBillingExpression(name string, candidate map[string]any) (expression string, unsupportedReason string) {
	if candidate == nil {
		return "", "The upstream did not return pricing data."
	}
	if mode, _ := candidate[billing_setting.BillingModeField].(string); mode == billing_setting.BillingModeTieredExpr {
		if expression, _ := candidate[billing_setting.BillingExprField].(string); strings.TrimSpace(expression) != "" {
			expression = strings.TrimSpace(expression)
			if err := billing_setting.SmokeTestExpr(expression); err != nil {
				return "", fmt.Sprintf("The upstream billing expression is invalid: %s", err.Error())
			}
			return expression, ""
		}
	}
	if expression, _ := candidate[billing_setting.BillingExprField].(string); strings.TrimSpace(expression) != "" {
		expression = strings.TrimSpace(expression)
		if err := billing_setting.SmokeTestExpr(expression); err != nil {
			return "", fmt.Sprintf("The upstream billing expression is invalid: %s", err.Error())
		}
		return expression, ""
	}

	price, fixed := numericCandidate(candidate, "model_price")
	if fixed {
		expression = `tier("request", fixed(` + decimal.NewFromFloat(price).String() + `))`
		if common.IsImageGenerationModel(name) {
			expression = `tier("image", fixed(` + decimal.NewFromFloat(price).String() + `)) * image_count`
		}
		if err := billing_setting.SmokeTestExpr(expression); err != nil {
			return "", fmt.Sprintf("The upstream fixed price is invalid: %s", err.Error())
		}
		return expression, ""
	}

	ratio, hasRatio := numericCandidate(candidate, "model_ratio")
	if !hasRatio {
		return "", "The upstream did not return a token or per-request price."
	}
	completionRatio, hasCompletion := numericCandidate(candidate, "completion_ratio")
	if !hasCompletion {
		return "", "The upstream did not return an output price (completion_ratio)."
	}
	input, err := legacyInputPricePerMillion(ratio)
	if err != nil {
		return "", fmt.Sprintf("The upstream input price is invalid: %s", err.Error())
	}
	output := input.Mul(decimal.NewFromFloat(completionRatio))

	var body strings.Builder
	body.WriteString(`tier("base", p * `)
	body.WriteString(input.String())
	body.WriteString(` + c * `)
	body.WriteString(output.String())

	for _, lane := range []struct {
		field    string
		variable string
	}{
		{"cache_ratio", "cr"},
		{"create_cache_ratio", "cc"},
		{"image_ratio", "img"},
		{"audio_ratio", "ai"},
	} {
		value, ok := numericCandidate(candidate, lane.field)
		if !ok || value == 1 {
			// A multiplier of 1 keeps those tokens in the base p/c price.
			continue
		}
		body.WriteString(" + " + lane.variable + " * ")
		body.WriteString(input.Mul(decimal.NewFromFloat(value)).String())
	}
	if audioRatio, hasAudio := numericCandidate(candidate, "audio_ratio"); hasAudio {
		if audioCompletion, hasCompletion := numericCandidate(candidate, "audio_completion_ratio"); hasCompletion && audioCompletion != 1 {
			body.WriteString(" + ao * ")
			body.WriteString(input.Mul(decimal.NewFromFloat(audioRatio)).Mul(decimal.NewFromFloat(audioCompletion)).String())
		}
	} else if audioCompletion, hasCompletion := numericCandidate(candidate, "audio_completion_ratio"); hasCompletion && audioCompletion != 1 {
		body.WriteString(" + ao * ")
		body.WriteString(input.Mul(decimal.NewFromFloat(audioCompletion)).String())
	}
	body.WriteString(")")

	expression = body.String()
	if err := billing_setting.SmokeTestExpr(expression); err != nil {
		return "", fmt.Sprintf("The transcribed upstream price is invalid: %s", err.Error())
	}
	return expression, ""
}

func numericCandidate(candidate map[string]any, field string) (float64, bool) {
	value, ok := candidate[field]
	if !ok {
		return 0, false
	}
	var number float64
	switch parsed := value.(type) {
	case float64:
		number = parsed
	case float32:
		number = float64(parsed)
	case int:
		number = float64(parsed)
	case int64:
		number = float64(parsed)
	default:
		return 0, false
	}
	if number < 0 || math.IsNaN(number) || math.IsInf(number, 0) {
		return 0, false
	}
	return number, true
}
