// Command ayvens-mcp is a read-only MCP server (stdio) for the Belgian
// used-car stock of Ayvens (usedcars.ayvens.com/nl-be).
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func main() {
	log.SetOutput(os.Stderr)
	ttl := 10 * time.Minute
	if v := os.Getenv("AYVENS_CACHE_TTL"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			ttl = d
		}
	}
	svc := NewService(ttl)
	server := newServer(svc)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := server.Run(ctx, &mcp.StdioTransport{}); err != nil && ctx.Err() == nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func newServer(svc *Service) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "ayvens", Version: "0.1.0"}, nil)

	mcp.AddTool(server, &mcp.Tool{
		Name: "search_cars",
		Description: "Search the full Belgian used-car stock of Ayvens (usedcars.ayvens.com/nl-be). " +
			"Shows the reservation status that AutoScout24 does not show: status Beschikbaar / Gereserveerd / Binnenkort beschikbaar, with reserved=true/available=true flags. " +
			"Status 'Gereserveerd voor Re-lease' (reserved_for_lease=true) is Ayvens' 'Reserved for UCL': reserved for a used-car lease customer rather than a buyer; the site itself just shows 'Gereserveerd'. " +
			"All filters optional; inventory is cached for 10 minutes. Every car has its showroom (Aartselaar, Luik) from the site's location filter; empty means the site lists no location.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in SearchParams) (*mcp.CallToolResult, *SearchResult, error) {
		res, err := svc.Search(ctx, in)
		if err != nil {
			return nil, nil, err
		}
		return nil, res, nil
	})

	type carIn struct {
		Car string `json:"car" jsonschema:"car id from search_cars (e.g. 390138-mercedes-benz-eqa or just 390138) or the full detail-page URL"`
	}
	mcp.AddTool(server, &mcp.Tool{
		Name: "get_car",
		Description: "Get the Ayvens detail page of one car: current reservation status, price, showroom (Te zien in), all specs, full equipment list, " +
			"derived flags heat_pump / tow_hitch / tow_hitch_prepared (only 'Vooruitrusting trekhaak': wiring, no hitch) / camera_360 (null = not mentioned, not proof of absence), battery SoH if published, WLTP range, warranty and maintenance history. " +
			"data_warnings lists inconsistencies in Ayvens' own data (title kWh vs. specs beyond gross/net, invalid maintenance dates). battery_kwh_title is usually gross, battery_kwh (specs) usually net.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in carIn) (*mcp.CallToolResult, *CarDetail, error) {
		res, err := svc.Detail(ctx, in.Car)
		if err != nil {
			return nil, nil, err
		}
		return nil, res, nil
	})
	return server
}
