package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"

	"github.com/pridkett/therealms/world"
)

func runMail(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New("usage: therealms mail status|check|retry|test --socket PATH --world-id ID")
	}
	action := args[0]
	fs := flag.NewFlagSet("therealms mail "+action, flag.ContinueOnError)
	socket := fs.String("socket", "", "private world worker socket")
	worldID := fs.String("world-id", "", "stable installation world ID")
	var recipient *int64
	var request *string
	switch action {
	case "status", "check", "retry":
	case "test":
		recipient = fs.Int64("recipient-id", 0, "your Afterbaud account ID")
		request = fs.String("request-id", "", "use the same request ID to recover a lost acknowledgment")
	default:
		return fmt.Errorf("unknown mail command %q", action)
	}
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	if fs.NArg() != 0 || *socket == "" || *worldID == "" {
		return errors.New("mail commands require --socket and --world-id")
	}
	if recipient != nil && *recipient <= 0 {
		return errors.New("mail test requires a positive --recipient-id")
	}
	client := world.NewClient(*socket)
	defer client.Close()
	var reply any
	var err error
	switch action {
	case "status":
		reply, err = client.MailDiagnostics(ctx, *worldID)
	case "check":
		reply, err = client.CheckMail(ctx, *worldID)
	case "retry":
		reply, err = client.RetryMail(ctx, *worldID)
	case "test":
		if *request == "" {
			*request = rand.Text()
		}
		reply, err = client.SendTestMail(ctx, world.MailTestRequest{
			MailAdminRequest: world.MailAdminRequest{WorldID: *worldID},
			RecipientID:      *recipient,
			RequestID:        *request,
		})
		if err != nil {
			return fmt.Errorf("mail test request %s: %w", *request, err)
		}
	}
	if err != nil {
		return err
	}
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	return encoder.Encode(reply)
}
