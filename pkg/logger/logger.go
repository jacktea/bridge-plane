package logger

import (
	"log"
	"os"
)

type Logger struct {
	*log.Logger
}

func New(component string) *Logger {
	return &Logger{
		Logger: log.New(os.Stdout, "["+component+"] ", log.LstdFlags|log.Lmicroseconds|log.LUTC),
	}
}
