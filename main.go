package main

import (
	"database/sql"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strconv"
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
	sess.AddHandler(func(_ *discordgo.Session, event *discordgo.MessageCreate) {
		if event.Author.Bot {
			return
		}

		honeypotChannelsStr, err := bot.QueryGuildConfig(event.GuildID, "honeypot.channel")
		if err != nil {
			fmt.Printf("Error processing honeypot channels: %s\n", err)
			return
		}

		typedInHoneypot := MatchesList([]string{event.ChannelID}, honeypotChannelsStr)
		if !typedInHoneypot {
			return
		}

		// Ignore if user is owner or admin
		if auth, err := bot.IsAuthorizedInGuild(event.GuildID, event.Author.ID, event.Member); auth {
			return
		} else if err != nil {
			fmt.Printf("Error processing authorization: %s\n", err)
			bot.Sess.ChannelMessageDelete(event.ChannelID, event.Message.ID, discordgo.WithAuditLogReason("Honeypot"))
			return
		}

		// Ignore if user is allowed by roles
		allowedRolesStr, err := bot.QueryGuildConfig(event.GuildID, "honeypot.allowed_roles")
		if err != nil {
			fmt.Printf("Error processing authorization: %s\n", err)
			bot.Sess.ChannelMessageDelete(event.ChannelID, event.Message.ID, discordgo.WithAuditLogReason("Honeypot"))
			return
		}
		if MatchesList(event.Member.Roles, allowedRolesStr) {
			return
		}

		// Delete message
		// TODO: notify server staff if no permission
		bot.Sess.ChannelMessageDelete(event.ChannelID, event.Message.ID, discordgo.WithAuditLogReason("Honeypot"))

		actionStr, err := bot.QueryGuildConfig(event.GuildID, "honeypot.action")
		if err != nil {
			fmt.Printf("Error processing honeypot action: %s\n", err)
			return
		}

		switch actionStr {
		case "send_message":
			// TODO: create infraction
			messageStr, err := bot.QueryGuildConfig(event.GuildID, "honeypot.message")
			if err != nil {
				fmt.Printf("Error processing honeypot message: %s\n", err)
				messageStr = ""
			}
			messageStr = strings.TrimSpace(messageStr)
			if messageStr == "" || len(messageStr) > 2000 {
				messageStr = "Invalid honeypot message"
			}
			// TODO: notify server staff if no permission
			_, err = bot.Sess.ChannelMessageSend(event.ChannelID, messageStr)
			if err != nil {
				fmt.Printf("Error sending honeypot message: %s\n", err)
				return
			}
		case "kick":
			// TODO: create infraction
			// TODO: notify server staff if no permission
			if err := sess.GuildMemberDelete(event.GuildID, event.Author.ID, discordgo.WithAuditLogReason("Honeypot")); err != nil {
				fmt.Printf("Error kicking member due to honeypot: %s\n", err)
				return
			}
		case "ban":
			// TODO: create infraction
			// TODO: allow temp bans
			delMessageDaysStr, err := bot.QueryGuildConfig(event.GuildID, "honeypot.delete_message_days")
			if err != nil {
				fmt.Printf("Error querying ban purge days: %s\n", err)
				delMessageDaysStr = "0"
			}
			if delMessageDaysStr == "" {
				delMessageDaysStr = "0"
			}
			delMessageDays, err := strconv.Atoi(delMessageDaysStr)
			if err != nil {
				// TODO: notify server staff
				delMessageDays = 0
			}
			if delMessageDays < 0 || delMessageDays > 7 {
				// TODO: notify server staff
				delMessageDays = 0
			}
			// TODO: notify server staff if no permission
			infr := Infraction{
				GID:          event.GuildID,
				UID:          event.Author.ID,
				ModeratorUID: "",
				ChannelID:    event.ChannelID,
				Reason:       "Automod: Honeypot",
			}

			if _, err := bot.CreateBan(&infr, false, delMessageDays); err != nil {
				fmt.Printf("Error banning member due to honeypot: %s\n", err)
				return
			}
		case "softban":
			// TODO: create infraction
			delMessageDaysStr, err := bot.QueryGuildConfig(event.GuildID, "honeypot.delete_message_days")
			if err != nil {
				fmt.Printf("Error querying ban purge days: %s\n", err)
				delMessageDaysStr = "0"
			}
			if delMessageDaysStr == "" {
				delMessageDaysStr = "0"
			}
			delMessageDays, err := strconv.Atoi(delMessageDaysStr)
			if err != nil {
				// TODO: notify server staff
				delMessageDays = 0
			}
			if delMessageDays < 0 || delMessageDays > 7 {
				// TODO: notify server staff
				delMessageDays = 0
			}
			// TODO: notify server staff if no permission
			if err := sess.GuildBanCreateWithReason(event.GuildID, event.Author.ID, "Honeypot", delMessageDays); err != nil {
				fmt.Printf("Error banning member due to honeypot: %s\n", err)
				return
			}
			// TODO: notify server staff if error OR no permission
			if err := sess.GuildBanDelete(event.GuildID, event.Author.ID, discordgo.WithAuditLogReason("Honeypot")); err != nil {
				fmt.Printf("Error unbanning member due to honeypot: %s\n", err)
				return
			}
		}
	})

	InitUnbanModals(bot)
	InitLogging(bot)
	InitInfractionsResolve(bot)
	InitConfigurator(bot)
}
