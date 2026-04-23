package events

import "github.com/google/uuid"

func seqKey(botID uuid.UUID) string {
	return "hub:bot-seq:" + botID.String()
}

func streamKey(botID uuid.UUID) string {
	return "hub:bot-events:" + botID.String()
}
