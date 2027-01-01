package spielsim

import (
	"encoding/json"

	"galaxyspar/internal/mcp"
)

// befehle steht im Spiel in der Antwort auf take_pilot.
var befehle = json.RawMessage(`[{"order":"hold","does":"Stop and stay"},{"order":"fly_to","needs":"sector, or x y z (km)","does":"Fly there and wait"},{"order":"dock","needs":"station","does":"Fly to the station and dock"},{"order":"retreat","does":"Fly to the nearest friendly station"},{"order":"follow","needs":"target (ship)","does":"Fly with the ship, through gates too"},{"order":"protect","needs":"target (ship)","does":"Fly with the ship and fight whoever threatens it"},{"order":"protect_station","needs":"station","does":"Guard the station"},{"order":"repair","does":"Repair it, it flies to the nearest yard by itself"},{"order":"rearm","does":"Buy missiles, torpedoes and flares for it"},{"order":"repair_modules","does":"Have its damaged modules mended"},{"order":"continue","does":"Go on with the work it had before"},{"order":"patrol","needs":"sector (none: the one it is in)","does":"Patrol the sector and fight what is hostile there"},{"order":"auto_trade","does":"Trade on its own"},{"order":"auto_mine","does":"Mine and sell on its own"},{"order":"auto_salvage","does":"Tow wrecks on its own"},{"order":"collect","needs":"id (none: every container near the ship)","does":"Take floating containers aboard"},{"order":"buy","needs":"ware, amount, station","does":"Buy goods"},{"order":"sell","needs":"ware, amount, station","does":"Sell goods it carries"},{"order":"attack","needs":"target (ship)","does":"Attack a hostile ship"},{"order":"attack_station","needs":"station","does":"Attack a hostile station"},{"order":"join_fleet","needs":"target (the leader's ship)","does":"Join the fleet of another ship"},{"order":"leave_fleet","does":"Leave its fleet and hold"},{"order":"fit_module","needs":"ship, slot, module","does":"Change a module of the ship for another"},{"order":"take_mission","needs":"id, ship","does":"Take an offered mission"},{"order":"do_mission","needs":"id, ship","does":"Take over one of the player's own missions"}]`)

func felder(s string) json.RawMessage {
	return json.RawMessage(`{"type":"object","properties":{` + s + `}}`)
}

var werkzeuge = []mcp.Tool{
	{Name: "pilots", InputSchema: felder("")},
	{Name: "take_pilot", InputSchema: felder(`"pilot":{"type":"string"}`)},
	{Name: "release_pilot", InputSchema: felder(`"pilot":{"type":"string"}`)},
	{Name: "wait", InputSchema: felder(`"continuous":{"type":"boolean"},"seconds":{"type":"number"}`)},
	{Name: "say", Description: "One line to the player.", InputSchema: json.RawMessage(`{"type":"object","properties":{"text":{"type":"string"}},"required":["text"]}`)},
	{Name: "state", Description: "Everything you see now, with ids.", InputSchema: felder(`"sector":{"type":"integer"}`)},
	{Name: "map", Description: "The sectors and their stations.", InputSchema: felder(`"from":{"type":"integer"},"jumps":{"type":"integer"}`)},
	{Name: "market", Description: "With station: what it sells and buys. With ware alone: where it is sold and bought.", InputSchema: felder(`"ship":{"type":"integer"},"station":{"type":"integer"},"ware":{"type":"string"}`)},
	{Name: "missions", Description: "The player's missions and the offers.", InputSchema: felder("")},
	{Name: "options", Description: "What is possible.", InputSchema: json.RawMessage(`{"type":"object","properties":{"about":{"type":"string","enum":["automation","finance","licences","ship_orders","modules","station_gear","ships","build","wares","blueprints"]},"ship":{"type":"integer"},"amount":{"type":"integer"}},"required":["about"]}`)},
	{Name: "order", Description: "Give the ship an order; its captain carries it out and it goes on by itself. A refusal says why.", InputSchema: json.RawMessage(`{"type":"object","properties":{"after":{"type":"boolean","description":"Put it after the orders it has instead of doing it now."},"amount":{"type":"integer"},"id":{"type":"integer"},"order":{"type":"string","enum":["hold","fly_to","dock","retreat","follow","protect","protect_station","repair","rearm","repair_modules","continue","patrol","auto_trade","auto_mine","auto_salvage","collect","buy","sell","attack","attack_station","clear_area","join_fleet","leave_fleet","take_mission","do_mission","fly_mission"]},"sector":{"type":"integer"},"ship":{"type":"integer"},"station":{"type":"integer"},"target":{"type":"integer"},"ware":{"type":"string"},"x":{"type":"number"},"y":{"type":"number"},"z":{"type":"number"}},"required":["order"]}`)},
}
