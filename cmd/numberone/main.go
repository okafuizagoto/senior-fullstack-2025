package main

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"

	"github.com/gofiber/fiber/v2"
	"github.com/redis/go-redis/v9"
)

var ctx = context.Background()

type User struct {
	Realname string `json: "realname"`
	Email    string `json: "email"`
	Password string `json: "password"`
}

func stringToSha1Hash(pass string) string {
	h := sha1.New()
	h.Write([]byte(pass))
	return hex.EncodeToString(h.Sum(nil))
}

func main() {
	rdb := redis.NewClient(&redis.Options{Addr: "localhost:6379"})
	app := fiber.New()

	app.Post("/login", func(c *fiber.Ctx) error {
		type ReqLogin struct {
			Username string `json:"username"`
			Password string `json:"password"`
		}

		var request ReqLogin
		if err := c.BodyParser(&request); err != nil {
			return c.Status(400).JSON(fiber.Map{
				"error": "Invalid Request",
			})
		}

		key := fmt.Sprintf("login_%s", request.Username)

		userString, err := rdb.Get(ctx, key).Result()
		if err == redis.Nil {
			return c.Status(404).JSON(fiber.Map{
				"error": "User not Found"})
		} else if err != nil {
			return c.Status(500).JSON(fiber.Map{"error": err.Error()})
		}

		var userWeb User
		if err := json.Unmarshal([]byte(userString), &userWeb); err != nil {
			return c.Status(500).JSON(fiber.Map{"error": "Failed to decode user data"})
		}

		hashPassword := stringToSha1Hash(request.Password)

		if hashPassword != userWeb.Password {
			return c.Status(401).JSON(fiber.Map{
				"error": "Invalid Password",
			})
		}

		return c.JSON(fiber.Map{
			"message":  "Login success",
			"realname": userWeb.Realname,
			"email":    userWeb.Email,
		})
	})

	app.Listen(":3000")
}
