package api

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"nhooyr.io/websocket"

	"github.com/freqtrade/hub/internal/control/auth"
)

func RegisterWSRoutes(group *gin.RouterGroup, hub *WSHub) {
	group.GET("/ws", func(c *gin.Context) {
		conn, err := websocket.Accept(c.Writer, c.Request, acceptOptions(c.GetHeader("Sec-WebSocket-Protocol")))
		if err != nil {
			c.Status(http.StatusBadRequest)
			return
		}
		defer conn.Close(websocket.StatusNormalClosure, "")
		if err := hub.Serve(c.Request.Context(), conn); err != nil {
			return
		}
	})
}

func acceptOptions(protocolHeader string) *websocket.AcceptOptions {
	options := &websocket.AcceptOptions{}
	if strings.Contains(protocolHeader, auth.WebSocketJWTProtocol) {
		options.Subprotocols = []string{auth.WebSocketJWTProtocol}
	}

	return options
}
