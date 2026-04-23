package api

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"nhooyr.io/websocket"
)

func RegisterWSRoutes(group *gin.RouterGroup, hub *WSHub) {
	group.GET("/ws", func(c *gin.Context) {
		conn, err := websocket.Accept(c.Writer, c.Request, nil)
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
