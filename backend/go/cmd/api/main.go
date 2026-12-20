package main

import (
	"os"

	"github.com/AnilKumarSingh9856/healthos/backend/go/internal/app"
)

func main() { os.Exit(app.Run(os.Args[1:])) }
