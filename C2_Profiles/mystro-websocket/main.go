package main

import (
	"github.com/MythicMeta/MythicContainer"
	websocketfunctions "MyContainer/websocket/c2functions"
)

func main() {
	websocketfunctions.Initialize()
	MythicContainer.StartAndRunForever([]MythicContainer.MythicServices{
		MythicContainer.MythicServiceC2,
	})
}
