package freqtradepaths

import (
	"errors"
	"path"
	"strings"

	"github.com/google/uuid"
)

const UserDir = "/freqtrade/user_data"

func ResolveDataDirRef(ref string) (string, error) {
	if strings.TrimSpace(ref) == "" {
		return "", errors.New("datadir ref is required")
	}
	if path.IsAbs(ref) {
		return "", errors.New("datadir ref must be relative")
	}
	cleaned := path.Clean(ref)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return "", errors.New("datadir ref must stay within user_data/data")
	}
	return path.Join(UserDir, "data", cleaned), nil
}

func StrategyTaskDir(taskID uuid.UUID) string {
	return path.Join(UserDir, "strategies", taskID.String())
}
