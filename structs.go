package main

import (
	"database/sql"
	"log"
	"slices"
	"strings"

	"github.com/graysus/discordgo"
)

type Bot struct {
	Sess *discordgo.Session
	DB   *sql.DB
}

func (bot *Bot) Reply(m *discordgo.Message, content string, options ...discordgo.RequestOption) (*discordgo.Message, error) {
	return bot.Sess.ChannelMessageSendReply(m.ChannelID, content, m.Reference(), options...)
}

func (bot *Bot) ReplyLog(m *discordgo.Message, content string, options ...discordgo.RequestOption) (msg *discordgo.Message) {
	msg, err := bot.Sess.ChannelMessageSendReply(m.ChannelID, content, m.Reference(), options...)
	if err != nil {
		log.Printf("Error sending reply: %s\n", err)
	}
	return
}

func (bot *Bot) QueryGuildConfig(gid string, key string) (value string, err error) {
	value = ""

	res, err := bot.DB.Query("select value from guild_config where gid = :1 and key = :2", gid, key)
	if err != nil {
		return
	}
	defer res.Close()

	if !res.Next() {
		return
	}

	if err = res.Scan(&value); err != nil {
		value = ""
		return
	}

	return
}

func (bot *Bot) IsAuthorizedInGuild(gid string, uid string, user *discordgo.Member) (bool, error) {
	if user.Permissions&discordgo.PermissionAdministrator != 0 {
		return true, nil
	}

	guild, err := bot.Sess.State.Guild(gid)
	if err == discordgo.ErrStateNotFound {
		guild, err = bot.Sess.Guild(gid)
	}

	if err != nil {
		return false, err
	}

	if guild.OwnerID == uid {
		return true, nil
	}

	return false, nil
}

func MatchesList(items []string, commaSeparatedList string) bool {
	for item := range strings.SplitSeq(commaSeparatedList, ",") {
		if slices.Contains(items, strings.TrimSpace(item)) {
			return true
		}
	}
	return false
}
