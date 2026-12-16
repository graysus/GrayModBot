package main

import (
	"errors"
	"fmt"
	"time"

	"github.com/graysus/discordgo"
	"golang.org/x/text/cases"
	"golang.org/x/text/language"
)

func AssignPunishment(punishment string, bot *Bot, m *discordgo.Message, param string) error {
	if m.GuildID == "" {
		bot.ReplyLog(m, "This command must be used in a server.")
		return nil
	}

	isAuthorized := false

	if m.Member.Permissions&discordgo.PermissionBanMembers != 0 {
		isAuthorized = true
	}

	var err error
	if !isAuthorized {
		isAuthorized, err = bot.IsAuthorizedInGuild(m.GuildID, m.Author.ID, m.Member)
		if err != nil {
			return err
		}
	}

	if !isAuthorized {
		bot.ReplyLog(m, "You do not have permission to use this command.")
		return nil
	}

	prsr := NewCommandParser(bot, m.GuildID, param)

	nopresent := false
	durationPresent := false
	bansave := false

	purgeDays := 7
	infrDuration := time.Duration(0)
	verb := ""

	switch punishment {
	case "ban":
		prsr.AddOptionVal("-purge-days", &nopresent, &purgeDays)
		prsr.AddOption("-save", &bansave)
		prsr.AddOptionVal("-d", &durationPresent, &infrDuration)
		prsr.AddOptionVal("-duration", &durationPresent, &infrDuration)
		verb = "Banned"
	case "softban":
		prsr.AddOptionVal("-purge-days", &nopresent, &purgeDays)
		verb = "Softbanned"
	case "unban":
		verb = "Unbanned"
	case "kick":
		verb = "Kicked"
	case "warn":
		verb = "Warned"
	case "note":
		verb = "Added note to"
	case "bonk":
		prsr.AddOptionVal("-d", &durationPresent, &infrDuration)
		prsr.AddOptionVal("-duration", &durationPresent, &infrDuration)
		verb = "Bonked"
	}

	err, msg := prsr.Parse()
	if err != nil {
		bot.ReplyLog(m, fmt.Sprintf("%s: %s", err, msg))
		return nil
	}

	var user *discordgo.User = nil

	if err, msg := prsr.ScanPos(&user); err != nil {
		bot.ReplyLog(m, fmt.Sprintf("%s: %s", err, msg))
		return nil
	}

	if user == nil {
		return errors.New("user is nil")
	}

	if punishment == "ban" && durationPresent {
		punishment = "tempban"
		verb = "Tempbanned"
	}

	if bansave {
		purgeDays = 0
	}

	reason := prsr.RemainingString()

	caseid, err := bot.CreatePunishment(&Infraction{
		GID:          m.GuildID,
		UID:          user.ID,
		ModeratorUID: m.Author.ID,
		ChannelID:    m.ChannelID,

		InfractionType: punishment,
		Reason:         reason,

		Duration: infrDuration,
	}, false, purgeDays)

	if err != nil {
		return err
	}

	_, err = bot.Sess.ChannelMessageSendComplex(m.ChannelID, &discordgo.MessageSend{
		Reference: m.Reference(),
		AllowedMentions: &discordgo.MessageAllowedMentions{
			Parse:       []discordgo.AllowedMentionType{},
			RepliedUser: true,
		},

		Content: fmt.Sprintf("%s user <@%s> (ID `%s`)\nCase ID: ||`%s`||", verb, user.ID, user.ID, caseid),
	})

	return err
}

func AssignPunishmentSlash(punishment string, bot *Bot, inter *discordgo.Interaction) error {
	if inter.GuildID == "" {
		bot.EphemeralResponseLog(inter, "This command must be used in a server.")
		return nil
	}

	isAuthorized := false

	if inter.Member.Permissions&discordgo.PermissionBanMembers != 0 {
		isAuthorized = true
	}

	var err error
	if !isAuthorized {
		isAuthorized, err = bot.IsAuthorizedInGuild(inter.GuildID, InteractionUser(inter).ID, inter.Member)
		if err != nil {
			return err
		}
	}

	if !isAuthorized {
		bot.EphemeralResponseLog(inter, "You do not have permission to use this command.")
		return nil
	}

	durationPresent := false
	bansave := false

	purgeDays := 7
	infrDuration := time.Duration(0)
	verb := ""

	switch punishment {
	case "ban":
		verb = "Banned"
	case "softban":
		verb = "Softbanned"
	case "unban":
		verb = "Unbanned"
	case "kick":
		verb = "Kicked"
	case "warn":
		verb = "Warned"
	case "note":
		verb = "Added note to"
	case "bonk":
		verb = "Bonked"
	}

	var user *discordgo.User = nil
	var reason string

	data := inter.ApplicationCommandData()
	for _, i := range data.Options {
		switch i.Name {
		case "user":
			user = i.UserValue(bot.Sess)
		case "reason":
			reason = i.StringValue()
		case "duration":
			durationPresent = true
			dur, err := ParseDuration(i.StringValue())
			if err != nil {
				bot.EphemeralResponseLog(inter, "Invalid duration provided.")
			}
			infrDuration = dur
		case "save_messages":
			purgeDays = 0
		case "purge_days":
			purgeDays = int(i.IntValue())
		}
	}

	if user == nil {
		// should be impossible
		bot.EphemeralResponseLog(inter, "A user must be provided.")
		return nil
	}

	if punishment == "ban" && durationPresent {
		punishment = "tempban"
		verb = "Tempbanned"
	}

	if bansave {
		purgeDays = 0
	}

	caseid, err := bot.CreatePunishment(&Infraction{
		GID:          inter.GuildID,
		UID:          user.ID,
		ModeratorUID: InteractionUser(inter).ID,
		ChannelID:    inter.ChannelID,

		InfractionType: punishment,
		Reason:         reason,

		Duration: infrDuration,
	}, false, purgeDays)

	if err != nil {
		return err
	}

	// TODO: add silent flag
	err = bot.ChannelMessageWithSource(inter, &discordgo.InteractionResponseData{
		AllowedMentions: &discordgo.MessageAllowedMentions{
			Parse:       []discordgo.AllowedMentionType{},
			RepliedUser: true,
		},

		Content: fmt.Sprintf("%s user <@%s> (ID `%s`)\nCase ID: ||`%s`||", verb, user.ID, user.ID, caseid),
	})

	return err
}

func AddSlashPunishmentCommand(bot *Bot, punishment string) {
	zero := float64(0)
	hasDuration := false
	hasSave := false
	hasPurge := false
	titlecased := cases.Title(language.English).String(punishment)

	cmd := &discordgo.ApplicationCommand{
		Name:        punishment,
		Description: titlecased + " a server member",

		Options: []*discordgo.ApplicationCommandOption{
			{
				Name:        "user",
				Description: "The user to " + punishment,
				Type:        discordgo.ApplicationCommandOptionUser,
				Required:    true,
			},
			{
				Name:        "reason",
				Description: "Reason for punishment",
				Type:        discordgo.ApplicationCommandOptionString,
				Required:    false,
			},
		},
	}

	switch punishment {
	case "ban":
		hasDuration = true
		hasSave = true
		hasPurge = true
	case "softban":
		hasPurge = true
	case "bonk":
		hasDuration = true
	}

	if hasDuration {
		cmd.Options = append(cmd.Options, &discordgo.ApplicationCommandOption{
			Name:        "duration",
			Description: "Duration of the punishment",
			Type:        discordgo.ApplicationCommandOptionString,
			Required:    false,
		})
	}
	if hasSave {
		cmd.Options = append(cmd.Options, &discordgo.ApplicationCommandOption{
			Name:        "save_messages",
			Description: "Save user messages (default: false)",
			Type:        discordgo.ApplicationCommandOptionBoolean,
			Required:    false,
		})
	}
	if hasPurge {
		cmd.Options = append(cmd.Options, &discordgo.ApplicationCommandOption{
			Name:        "purge_days",
			Description: "Days of message content to purge (default: 7)",
			Type:        discordgo.ApplicationCommandOptionInteger,
			Required:    false,
			MinValue:    &zero,
			MaxValue:    7,
		})
	}

	bot.AddAppCommand(func(bot *Bot, inter *discordgo.Interaction) error {
		return AssignPunishmentSlash(punishment, bot, inter)
	}, cmd)
}

func AddCommandsPunish() {
	commands["ban"] = func(bot *Bot, m *discordgo.Message, param string) error {
		return AssignPunishment("ban", bot, m, param)
	}
	commands["unban"] = func(bot *Bot, m *discordgo.Message, param string) error {
		return AssignPunishment("unban", bot, m, param)
	}
	commands["warn"] = func(bot *Bot, m *discordgo.Message, param string) error {
		return AssignPunishment("warn", bot, m, param)
	}
	commands["note"] = func(bot *Bot, m *discordgo.Message, param string) error {
		return AssignPunishment("note", bot, m, param)
	}
	commands["kick"] = func(bot *Bot, m *discordgo.Message, param string) error {
		return AssignPunishment("kick", bot, m, param)
	}
	commands["bonk"] = func(bot *Bot, m *discordgo.Message, param string) error {
		return AssignPunishment("bonk", bot, m, param)
	}
}

func InitSlashPunish(bot *Bot) {
	AddSlashPunishmentCommand(bot, "ban")
	AddSlashPunishmentCommand(bot, "unban")
	AddSlashPunishmentCommand(bot, "kick")
	AddSlashPunishmentCommand(bot, "softban")
	AddSlashPunishmentCommand(bot, "warn")
	AddSlashPunishmentCommand(bot, "note")
	// bonk shall not be added as a slash command due to its unserious nature
}
