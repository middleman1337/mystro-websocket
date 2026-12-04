package main

import (
	"github.com/middleman1337/mystro-container"
	websocketfunctions "MyContainer/websocket/c2functions"
)

func main() {
	websocketfunctions.Initialize()
	MythicContainer.StartAndRunForever([]MythicContainer.MythicServices{
		MythicContainer.MythicServiceC2,
	})
}
