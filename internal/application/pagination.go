package application

import (
	"github.com/zrdv/runsom/internal/domain"
)

// Вопросы:
// 1. Стоило ли называть этот файл pagination
// 2. Не мог выбрать нормальное название,  назвал ActivityWithPayout. Какое лучше?
// 3. Не могу сформировать модель, как агрегировать данные.
//    Нужны ли разные структуры, для карточки и деталей? Или это один запрос?

type ActivityWithPayout struct {
	Activity              domain.Activity
	Decision              *domain.ActivityDecision
	CreditedAmountKopecks *int64
	PayoutStatus          *domain.PayoutStatus
	PayoutFailureReason   *domain.PayoutFailureReason
}
