package runtimeconfig

var AllowedPaths = map[string]struct{}{
	"timeframe":                     {},
	"minimal_roi":                  {},
	"stoploss":                     {},
	"use_exit_signal":              {},
	"exit_profit_only":             {},
	"ignore_roi_if_entry_signal":   {},
	"unfilledtimeout":              {},
	"max_open_trades":              {},
	"order_types":                  {},
	"order_time_in_force":          {},
	"pairlists":                    {},
	"exchange.pair_whitelist":      {},
	"exchange.pair_blacklist":      {},
}
