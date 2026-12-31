// Command mcp lets an AI client read a company's approval policy and try out changes to it. It
// speaks the Model Context Protocol over standard input and output. It cannot save anything.
package main

import (
	"context"
	"log"
	"os"
	"os/signal"

	"github.com/A-RYAN-1/smart-rule-based-approval-engine/mcp/internal/approval"
	"github.com/A-RYAN-1/smart-rule-based-approval-engine/mcp/internal/tools"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const version = "0.1.0"

func main() {
	// Standard output carries the protocol, so messages for people go to standard error.
	log.SetFlags(0)
	log.SetPrefix("approval-engine mcp: ")

	base, email, password := os.Getenv("APPROVAL_URL"), os.Getenv("APPROVAL_EMAIL"), os.Getenv("APPROVAL_PASSWORD")
	if base == "" || email == "" || password == "" {
		log.Fatal("set APPROVAL_URL, APPROVAL_EMAIL and APPROVAL_PASSWORD (an admin account)")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := tools.New(approval.New(base, email, password), version).Run(ctx, &mcp.StdioTransport{}); err != nil && ctx.Err() == nil {
		log.Fatal(err)
	}
}
