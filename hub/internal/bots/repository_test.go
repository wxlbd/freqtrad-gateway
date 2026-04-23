//go:build integration

package bots

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

func TestRepository_FindByName_ReturnsBot(t *testing.T) {
	t.Parallel()

	db, _ := openTestDB(t, nil)
	repo := NewRepository(db)

	bot := &Bot{
		ID:           uuid.Must(uuid.NewRandom()),
		Name:         "dryrun-a",
		Mode:         "trade_dry",
		BaseURL:      "http://localhost:8080",
		WSBaseURL:    "ws://localhost:8080",
		CredentialID: uuid.Must(uuid.NewRandom()),
		State:        "offline",
	}
	creds := credentialModel{
		ID:          bot.CredentialID,
		UsernameEnc: []byte("user-1"),
		PasswordEnc: []byte("pass-1"),
		WSTokenEnc:  []byte("token-1"),
		DEKWrapped:  []byte("wrapped-1"),
		Nonce:       []byte("nonce-1"),
		KeyVersion:  1,
	}
	if err := repo.Create(context.Background(), bot, creds); err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	got, err := repo.FindByName(context.Background(), "dryrun-a")
	if err != nil {
		t.Fatalf("FindByName() error = %v", err)
	}
	if got.ID != bot.ID {
		t.Fatalf("bot ID = %s, want %s", got.ID, bot.ID)
	}
	if got.Name != bot.Name {
		t.Fatalf("name = %q, want %q", got.Name, bot.Name)
	}
}

func TestRepository_RotateCredentials_UpdatesExistingCredentialRow(t *testing.T) {
	t.Parallel()

	db, _ := openTestDB(t, nil)
	repo := NewRepository(db)

	bot := &Bot{
		ID:           uuid.Must(uuid.NewRandom()),
		Name:         "dryrun-a",
		Mode:         "trade_dry",
		BaseURL:      "http://localhost:8080",
		WSBaseURL:    "ws://localhost:8080",
		CredentialID: uuid.Must(uuid.NewRandom()),
		State:        "offline",
	}
	creds := credentialModel{
		ID:          bot.CredentialID,
		UsernameEnc: []byte("user-1"),
		PasswordEnc: []byte("pass-1"),
		WSTokenEnc:  []byte("token-1"),
		DEKWrapped:  []byte("wrapped-1"),
		Nonce:       []byte("nonce-1"),
		KeyVersion:  1,
	}
	if err := repo.Create(context.Background(), bot, creds); err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	updated := credentialModel{
		UsernameEnc: []byte("user-2"),
		PasswordEnc: []byte("pass-2"),
		WSTokenEnc:  []byte("token-2"),
		DEKWrapped:  []byte("wrapped-2"),
		Nonce:       []byte("nonce-2"),
		KeyVersion:  1,
	}
	if err := repo.RotateCredentials(context.Background(), bot.ID, updated); err != nil {
		t.Fatalf("RotateCredentials() error = %v", err)
	}

	stored, err := repo.GetCredentialByBotID(context.Background(), bot.ID)
	if err != nil {
		t.Fatalf("GetCredentialByBotID() error = %v", err)
	}
	if string(stored.UsernameEnc) != "user-2" {
		t.Fatalf("username_enc = %q, want %q", string(stored.UsernameEnc), "user-2")
	}
	if string(stored.PasswordEnc) != "pass-2" {
		t.Fatalf("password_enc = %q, want %q", string(stored.PasswordEnc), "pass-2")
	}
	if string(stored.WSTokenEnc) != "token-2" {
		t.Fatalf("ws_token_enc = %q, want %q", string(stored.WSTokenEnc), "token-2")
	}

	var botCount int64
	if err := db.Table("bots").Count(&botCount).Error; err != nil {
		t.Fatalf("count bots error = %v", err)
	}
	if botCount != 1 {
		t.Fatalf("bot count = %d, want %d", botCount, 1)
	}

	var credentialCount int64
	if err := db.Table("bot_credentials").Count(&credentialCount).Error; err != nil {
		t.Fatalf("count bot_credentials error = %v", err)
	}
	if credentialCount != 1 {
		t.Fatalf("credential count = %d, want %d", credentialCount, 1)
	}
}
