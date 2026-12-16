package main

import (
	"database/sql"
	"errors"
	"fmt"
	"log"
	"slices"
	"strconv"
	"sync"

	"github.com/graysus/discordgo"
)

type Bot struct {
	Sess            *discordgo.Session
	DB              *sql.DB
	configMap       *map[string]*ConfigView
	commandHandlers map[string]SlashCommandHandler

	ResolvesState *ResolvesState
}
type ResolvesState struct {
	sync.RWMutex
	Resolves map[string]InfractionResolve
}

type SlashCommandHandler = func(bot *Bot, inter *discordgo.Interaction) error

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

func (bot *Bot) ModifyGuildConfig(gid string, key string, value string) error {
	res, err := bot.DB.Query("replace into guild_config (gid, key, value) values (:1, :2, :3)", gid, key, value)
	if err != nil {
		return err
	}
	defer res.Close()

	return nil
}

func (bot *Bot) IsAuthorizedInGuild(gid string, uid string, user *discordgo.Member) (bool, error) {
	if gid == "" {
		return false, errors.New("Must be used in a server.")
	}

	if bot.Sess.Mode == discordgo.ModeFluxer {
		roles, err := bot.Sess.GuildRoles(gid)
		if err != nil {
			return false, err
		}
		for _, role := range roles {
			if !slices.Contains(user.Roles, role.ID) {
				continue
			}

			if role.Permissions&discordgo.PermissionAdministrator != 0 {
				return true, nil
			}
		}
	} else {
		if user.Permissions&discordgo.PermissionAdministrator != 0 {
			return true, nil
		}
	}

	guild, err := bot.Sess.State.Guild(gid)
	if err == discordgo.ErrStateNotFound || (err == nil && guild.OwnerID == "") {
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

func (bot *Bot) GetUsername(user *discordgo.User) string {
	if user.Discriminator == "" || user.Discriminator == "0" {
		return user.Username
	} else {
		return user.Username + "#" + user.Discriminator
	}
}

func (bot *Bot) GetUsernameByID(id string) (string, error) {
	user, err := bot.Sess.User(id)
	if err != nil {
		return "", err
	}

	return bot.GetUsername(user), nil
}

func (bot *Bot) GetMessageLink(message *discordgo.Message) string {
	uri := discordgo.AddEndChar(bot.Sess.Endpoints.Discord, "/")
	uri += fmt.Sprintf("channels/%s/%s/%s", message.GuildID, message.ChannelID, message.ID)
	return uri
}

func (bot *Bot) GetScopeString() string {
	switch bot.Sess.Mode {
	case discordgo.ModeDiscord:
		return "discord"
	case discordgo.ModeFluxer:
		return "fluxer_" + bot.Sess.Instance
	default:
		return "unknown_" + strconv.Itoa(bot.Sess.Mode)
	}
}

func (bot *Bot) ChannelMessageWithSource(inter *discordgo.Interaction, data *discordgo.InteractionResponseData) error {
	return bot.Sess.InteractionRespond(inter, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseChannelMessageWithSource,
		Data: data,
	})
}

func (bot *Bot) Response(inter *discordgo.Interaction, s string, ephemeral bool) error {
	return bot.ChannelMessageWithSource(inter, &discordgo.InteractionResponseData{
		Content: s,
		Flags:   discordgo.MessageFlagsEphemeral,
	})
}

func (bot *Bot) ResponseLog(inter *discordgo.Interaction, s string, ephemeral bool) {
	ephFlag := discordgo.MessageFlags(0)
	if ephemeral {
		ephFlag |= discordgo.MessageFlagsEphemeral
	}
	err := bot.ChannelMessageWithSource(inter, &discordgo.InteractionResponseData{
		Content: s,
		Flags:   ephFlag,
	})
	if err != nil {
		log.Printf("Error sending response: %s\n", err)
	}
}

func (bot *Bot) EphemeralResponse(inter *discordgo.Interaction, s string) error {
	return bot.ChannelMessageWithSource(inter, &discordgo.InteractionResponseData{
		Content: s,
		Flags:   discordgo.MessageFlagsEphemeral,
	})
}

func (bot *Bot) EphemeralResponseLog(inter *discordgo.Interaction, s string) {
	err := bot.ChannelMessageWithSource(inter, &discordgo.InteractionResponseData{
		Content: s,
		Flags:   discordgo.MessageFlagsEphemeral,
	})
	if err != nil {
		log.Printf("Error sending response: %s\n", err)
	}
}

func (bot *Bot) AddAppCommand(hndl SlashCommandHandler, cmd *discordgo.ApplicationCommand) {
	if cmd == nil {
		panic("Command is set to nil")
	}
	bot.commandHandlers[cmd.Name] = hndl
	if _, err := bot.Sess.ApplicationCommandCreate(bot.Sess.State.User.ID, "", cmd); err != nil {
		fmt.Println("Error creating command " + cmd.Name + ": " + err.Error())
	}
}
