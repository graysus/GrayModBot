package main

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/graysus/discordgo"
)

func InitHoneypot(bot *Bot) {

	bot.Sess.AddHandler(func(_ *discordgo.Session, event *discordgo.MessageCreate) {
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
			// TODO: notify server staff if no permission
			infr := Infraction{
				GID:          event.GuildID,
				UID:          event.Author.ID,
				ModeratorUID: "",
				ChannelID:    event.ChannelID,
				Reason:       "Automod: Honeypot",
			}

			if _, err := bot.CreateKick(&infr, false); err != nil {
				fmt.Printf("Error kicking member due to honeypot: %s\n", err)
				return
			}
		case "ban":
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

			if _, err := bot.CreateSoftban(&infr, false, delMessageDays); err != nil {
				fmt.Printf("Error banning member due to honeypot: %s\n", err)
				return
			}
		}
	})
}
