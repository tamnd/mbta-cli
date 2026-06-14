package mbta

import (
	"context"
	"time"

	"github.com/tamnd/any-cli/kit"
	"github.com/tamnd/any-cli/kit/errs"
)

// domain.go exposes mbta as a kit Domain driver.
//
// A multi-domain host (ant) enables it with a single blank import:
//
//	import _ "github.com/tamnd/mbta-cli/mbta"
func init() { kit.Register(Domain{}) }

// Domain is the MBTA driver.
type Domain struct{}

// Info describes the scheme, the hostnames a pasted link is matched against,
// and the identity reused for the binary's help and version.
func (Domain) Info() kit.DomainInfo {
	return kit.DomainInfo{
		Scheme: "mbta",
		Hosts:  []string{Host},
		Identity: kit.Identity{
			Binary: "mbta",
			Short:  "MBTA transit data from api-v3.mbta.com",
			Long: `mbta fetches Massachusetts Bay Transportation Authority transit data
from the public MBTA API (api-v3.mbta.com). No API key required. Supports
route listing, stop lookup, arrival predictions, live vehicle positions,
and service alerts.`,
			Site: Host,
			Repo: "https://github.com/tamnd/mbta-cli",
		},
	}
}

// Register installs the client factory and every operation onto app.
func (Domain) Register(app *kit.App) {
	app.SetClient(newClient)

	kit.Handle(app, kit.OpMeta{
		Name:    "routes",
		Group:   "read",
		List:    true,
		Summary: "List transit routes",
	}, routesOp)

	kit.Handle(app, kit.OpMeta{
		Name:    "stops",
		Group:   "read",
		List:    true,
		Summary: "List stops on a route",
	}, stopsOp)

	kit.Handle(app, kit.OpMeta{
		Name:    "predictions",
		Group:   "read",
		List:    true,
		Summary: "Show arrival predictions for a route",
	}, predictionsOp)

	kit.Handle(app, kit.OpMeta{
		Name:    "vehicles",
		Group:   "read",
		List:    true,
		Summary: "Show live vehicle positions for a route",
	}, vehiclesOp)

	kit.Handle(app, kit.OpMeta{
		Name:    "alerts",
		Group:   "read",
		List:    true,
		Summary: "Show service alerts for a route",
	}, alertsOp)
}

// newClient builds the client from host-resolved config.
func newClient(_ context.Context, cfg kit.Config) (any, error) {
	c := DefaultConfig()
	if cfg.UserAgent != "" {
		c.UserAgent = cfg.UserAgent
	}
	if cfg.Rate > 0 {
		c.Rate = cfg.Rate
	}
	if cfg.Retries > 0 {
		c.Retries = cfg.Retries
	}
	if cfg.Timeout > 0 {
		c.Timeout = cfg.Timeout
	}
	return NewClient(c), nil
}

// --- inputs ---

type routesInput struct {
	Type   string        `kit:"flag" help:"comma-separated route types (0=light rail,1=subway,2=commuter,3=bus,4=ferry)"`
	Limit  int           `kit:"flag,inherit" help:"max results"`
	Delay  time.Duration `kit:"flag,inherit" help:"minimum spacing between requests"`
	Client *Client       `kit:"inject"`
}

type stopsInput struct {
	Route  string        `kit:"flag" help:"route id (e.g. Red, Green-B, 1)"`
	Limit  int           `kit:"flag,inherit" help:"max results"`
	Delay  time.Duration `kit:"flag,inherit" help:"minimum spacing between requests"`
	Client *Client       `kit:"inject"`
}

type predictionsInput struct {
	Route  string        `kit:"flag" help:"route id (e.g. Red)"`
	Limit  int           `kit:"flag,inherit" help:"max results (default 20)"`
	Delay  time.Duration `kit:"flag,inherit" help:"minimum spacing between requests"`
	Client *Client       `kit:"inject"`
}

type vehiclesInput struct {
	Route  string        `kit:"flag" help:"route id (e.g. Red)"`
	Limit  int           `kit:"flag,inherit" help:"max results"`
	Delay  time.Duration `kit:"flag,inherit" help:"minimum spacing between requests"`
	Client *Client       `kit:"inject"`
}

type alertsInput struct {
	Route  string        `kit:"flag" help:"route id (e.g. Red); empty = all routes"`
	Limit  int           `kit:"flag,inherit" help:"max results"`
	Delay  time.Duration `kit:"flag,inherit" help:"minimum spacing between requests"`
	Client *Client       `kit:"inject"`
}

// --- handlers ---

func routesOp(ctx context.Context, in routesInput, emit func(Route) error) error {
	items, err := in.Client.Routes(ctx, in.Type)
	if err != nil {
		return mapErr(err)
	}
	for _, item := range items {
		if err := emit(item); err != nil {
			return err
		}
	}
	return nil
}

func stopsOp(ctx context.Context, in stopsInput, emit func(Stop) error) error {
	items, err := in.Client.Stops(ctx, in.Route, in.Limit)
	if err != nil {
		return mapErr(err)
	}
	for _, item := range items {
		if err := emit(item); err != nil {
			return err
		}
	}
	return nil
}

func predictionsOp(ctx context.Context, in predictionsInput, emit func(Prediction) error) error {
	items, err := in.Client.Predictions(ctx, in.Route, in.Limit)
	if err != nil {
		return mapErr(err)
	}
	for _, item := range items {
		if err := emit(item); err != nil {
			return err
		}
	}
	return nil
}

func vehiclesOp(ctx context.Context, in vehiclesInput, emit func(Vehicle) error) error {
	items, err := in.Client.Vehicles(ctx, in.Route, in.Limit)
	if err != nil {
		return mapErr(err)
	}
	for _, item := range items {
		if err := emit(item); err != nil {
			return err
		}
	}
	return nil
}

func alertsOp(ctx context.Context, in alertsInput, emit func(Alert) error) error {
	items, err := in.Client.Alerts(ctx, in.Route, in.Limit)
	if err != nil {
		return mapErr(err)
	}
	for _, item := range items {
		if err := emit(item); err != nil {
			return err
		}
	}
	return nil
}

// --- Resolver ---

// Classify turns an input into the canonical (type, id).
func (Domain) Classify(input string) (uriType, id string, err error) {
	if input == "" {
		return "", "", errs.Usage("empty mbta reference")
	}
	id = stripPrefix(input, Host)
	return "route", id, nil
}

// Locate returns the live https URL for a (type, id).
func (Domain) Locate(uriType, id string) (string, error) {
	switch uriType {
	case "route":
		return "https://" + Host + "/routes/" + id, nil
	default:
		return "", errs.Usage("mbta has no resource type %q", uriType)
	}
}

// mapErr converts a library error into the kit error kind.
func mapErr(err error) error {
	return err
}
