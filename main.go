package main

import (
	"database/sql"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/graysus/discordgo"
	_ "github.com/mattn/go-sqlite3"
)

type CommandHandler = func(bot *Bot, m *discordgo.Message, param string) error

var commands map[string]CommandHandler

func main() {
	commands = map[string]CommandHandler{}
	AddCommands()
	TimedComponentsStartup()

	x1 := make(chan bool, 1)
	x2 := make(chan bool, 1)

	go StartBot("discord", x1)
	go StartBot("fluxer", x2)

	termSignal := make(chan os.Signal, 1)
	signal.Notify(termSignal, syscall.SIGINT, syscall.SIGTERM)
	<-termSignal

	x1 <- true
	x2 <- true

	<-x1
	<-x2
}

func StartBot(startMode string, termWait chan bool) {
	tokenfile := "TOKEN"
	if startMode != "discord" {
		tokenfile += "-" + startMode
	}

	tokenbyte, err := os.ReadFile(tokenfile)
	if err != nil {
		log.Fatalf("Error reading token: %s\n", err)
	}

	token := strings.TrimSpace(string(tokenbyte))

	sess, err := discordgo.New("Bot " + token)
	if err != nil {
		log.Fatalf("Error creating session: %s\n", err)
	}

	switch startMode {
	case "discord":
		sess.SetupDiscord()
	case "fluxer":
		sess.SetupFluxer("https://fluxer.com")
	}
	sess.Identify.Intents = discordgo.IntentsAll

	if err := sess.Open(); err != nil {
		log.Fatalf("Error opening session: %s\n", err)
	}

	defer sess.Close()

	log.Println("* Created session for: " + startMode)

	Ready(sess)

	<-termWait
	log.Println("* Stopping: " + startMode)
	defer func() {
		// only run when done with everything else
		termWait <- false
		log.Println("* Stopped: " + startMode)
	}()
}

func Ready(sess *discordgo.Session) {
	sess.State.MaxMessageCount = 1000

	db, err := sql.Open("sqlite3", "file:Data.db")
	if err != nil {
		log.Printf("Failed to open DB: %s\n", err)
		db = nil
	}

	bot := &Bot{
		Sess: sess,
		DB:   db,

		ResolvesState: &ResolvesState{
			Resolves: map[string]InfractionResolve{},
		},
	}

	sess.AddHandler(func(_ *discordgo.Session, event *discordgo.MessageCreate) {
		if event.Author.Bot {
			return
		}
		if after, found := strings.CutPrefix(event.Content, "mb!"); found {
			command := strings.SplitN(after, " ", 2)
			param := ""
			if len(command) >= 2 {
				param = command[1]
			}
			fn, ok := commands[command[0]]
			if !ok {
				// no such command
				return
			}

			if err := fn(bot, event.Message, param); err != nil {
				bot.ReplyLog(event.Message, "An error occurred processing this command")
				fmt.Printf("Error processing command %s: %s\n", command, err.Error())
			}
		}
	})

	InitHoneypot(bot)
	InitUnbanModals(bot)
	InitLogging(bot)
	InitInfractionsResolve(bot)
	InitConfigurator(bot)
	InitTimedComponents(bot)
	InitSlash(bot)
}
