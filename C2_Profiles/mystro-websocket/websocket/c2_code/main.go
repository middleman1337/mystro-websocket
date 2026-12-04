package main

import (
	"github.com/middleman1337/mystro-container/logging"
)

func main() {
	if err := loadConfig(); err != nil {
		logging.LogFatalError(err, "Failed to read the config of the websocket profile")
		return
	}
	for index := range config.Instances {
		instance := config.Instances[index]
		logging.LogInfo("Initializing websocket server", "instance", index+1, "port", instance.Port)
		go newServer(instance).Run()
	}
	forever := make(chan bool)
	<-forever
}
