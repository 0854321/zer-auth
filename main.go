package main

import (
	"github.com/oneo-me/nsgo"
	"zer-auth/internal/app"
)

func main() {
	nsgo.Run(app.Root(app.Config{}), nsgo.KeepAliveOnClose(true))
}
