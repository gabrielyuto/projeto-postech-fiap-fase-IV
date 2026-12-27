package main

import (
	"encoding/json"
	"log/slog"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go/aws"
	"github.com/aws/aws-sdk-go/service/sqs"
)

// Evento que será enviado para a fila
type EvaluationEvent struct {
	UserID    string    `json:"user_id"`
	FlagName  string    `json:"flag_name"`
	Result    bool      `json:"result"`
	Timestamp time.Time `json:"timestamp"`
}

// sendEvaluationEvent envia um evento para a fila SQS
func (a *App) sendEvaluationEvent(userID, flagName string, result bool) {
	safeUserID := strings.ReplaceAll(userID, "\n", "")
	safeUserID = strings.ReplaceAll(safeUserID, "\r", "")

	safeFlagName := strings.ReplaceAll(flagName, "\n", "")
	safeFlagName = strings.ReplaceAll(safeFlagName, "\r", "")

	// Se a URL da fila não foi configurada, apenas loga localmente e sai.
	if a.SqsSvc == nil || a.SqsQueueURL == "" {
		slog.Info("[SQS_DISABLED] Evento",
			"user_id", safeUserID,
			"flag", safeFlagName,
			"result", result,
		)
		return
	}

	event := EvaluationEvent{
		UserID:    userID,
		FlagName:  flagName,
		Result:    result,
		Timestamp: time.Now().UTC(),
	}

	body, err := json.Marshal(event)
	if err != nil {
		safeErr := strings.ReplaceAll(err.Error(), "\n", "")
		safeErr = strings.ReplaceAll(safeErr, "\r", "")
		slog.Error("Erro ao serializar evento SQS",
			"flag", safeFlagName,
			"error", safeErr,
		)
		return
	}

	// Envia a mensagem
	_, err = a.SqsSvc.SendMessage(&sqs.SendMessageInput{
		MessageBody: aws.String(string(body)),
		QueueUrl:    aws.String(a.SqsQueueURL),
	})

	if err != nil {
		safeErr := strings.ReplaceAll(err.Error(), "\n", "")
		safeErr = strings.ReplaceAll(safeErr, "\r", "")
		slog.Error("Erro ao enviar mensagem para SQS",
			"flag", safeFlagName,
			"error", safeErr,
		)
		return
	}

	slog.Info("Evento de avaliação enviado para SQS", "flag", safeFlagName)
}