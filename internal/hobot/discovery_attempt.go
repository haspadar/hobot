package hobot

import (
	"context"
	"errors"
)

// discoveryAttempt contains only bounded classifications, never upstream data.
type discoveryAttempt struct {
	Method       string `json:"method"`
	Route        string `json:"route"`
	SourceStatus int    `json:"source_status,omitempty"`
	Outcome      string `json:"outcome"`
}

func discoveryOutcome(result Result, err error, ctx context.Context, contains string) string {
	switch {
	case discoveryRefused(result):
		return "refusal"
	case errors.Is(ctx.Err(), context.Canceled) || errors.Is(err, context.Canceled):
		return "cancelled"
	case errors.Is(ctx.Err(), context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, errUpstreamIdleTimeout):
		return "timeout"
	case err != nil:
		return "error"
	case result.Status < 200 || result.Status >= 300:
		return "source_status"
	case discoveryBody(result) == "":
		return "empty_body"
	case !discoverySucceeded(result, nil, contains):
		return "content_mismatch"
	default:
		return "success"
	}
}

func discoveryOutcomeText(outcome string) string {
	switch outcome {
	case "proxy_unavailable":
		return "соединение с прокси недоступно"
	case "success":
		return "успех: подходящее содержимое"
	case "empty_body":
		return "пустой ответ"
	case "content_mismatch":
		return "содержимое не совпало с --contains"
	case "source_status":
		return "статус источника вне 2xx"
	case "refusal":
		return "отказ источника или challenge"
	case "timeout":
		return "тайм-аут"
	case "cancelled":
		return "отменено"
	case "headers_unavailable":
		return "не удалось получить браузерные заголовки"
	case "unsafe_method_blocked":
		return "небезопасный сетевой метод заблокирован"
	case "child_target_blocked":
		return "дочерняя цель браузера заблокирована"
	default:
		return "ошибка выполнения"
	}
}

func discoveryStopText(reason string) string {
	switch reason {
	case "budget":
		return "исчерпан общий бюджет времени"
	case "attempt_limit":
		return "достигнут лимит попыток"
	case "no_match":
		return "выполненные способы не дали подходящего содержимого"
	default:
		return discoveryOutcomeText(reason)
	}
}
