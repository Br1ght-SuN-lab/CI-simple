package domain

import (
	"fmt"
	"strings"
	"time"
)

const MaxFile = 5 << 20

type Submission struct {
	ID         string    `json:"id"`
	Student    string    `json:"student"`
	Assignment string    `json:"assignment"`
	Filename   string    `json:"filename"`
	Created    time.Time `json:"created"`
}
type Report struct {
	Submission
	Success bool   `json:"success"`
	Status  string `json:"status"`
	Details string `json:"details"`
}

func (s Submission) Validate() error {
	if strings.TrimSpace(s.Student) == "" || strings.TrimSpace(s.Assignment) == "" {
		return fmt.Errorf("студент и задание обязательны")
	}
	if len(s.Student) > 200 || len(s.Assignment) > 200 {
		return fmt.Errorf("метаданные слишком длинные")
	}
	return nil
}

func Check(s Submission, data []byte) Report {
	r := Report{Submission: s, Status: "failed", Details: "Файл пуст"}
	if len(data) > 0 {
		r.Success = true
		r.Status = "passed"
		r.Details = "Файл непустой. Проверка размера пройдена; компиляция и проверка синтаксиса не выполнялись."
	}
	return r
}
