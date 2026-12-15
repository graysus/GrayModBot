package main

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/graysus/discordgo"
)

func AssignPunishment(punishment string, bot *Bot, m *discordgo.Message, param string) error {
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

func AddCommands() {
	AddConfigurator()
	commands["hello"] = func(bot *Bot, m *discordgo.Message, param string) error {
		bot.ReplyLog(m, "Hello, world!")
		return nil
	}

	commands["debug punish"] = func(bot *Bot, m *discordgo.Message, param string) error {
		params := strings.SplitN(param, " ", 2)
		cmd, param := params[0], params[1]

		return AssignPunishment(cmd, bot, m, param)
	}

	commands["debug parsetest"] = func(bot *Bot, m *discordgo.Message, param string) error {
		prsr := NewCommandParser(bot, m.GuildID, param)

		// params := strings.SplitN(param, " ", 2)
		// mode, value := params[0], params[1]
		var stringval string
		var intval int
		var floatval float64
		var user *discordgo.User
		var role *discordgo.Role
		var channel *discordgo.Channel
		var infr *Infraction

		stringPresent, intPresent, floatPresent := false, false, false
		userPresent, rolePresent, channelPresent := false, false, false
		casePresent := false

		prsr.AddOptionVal("-string", &stringPresent, &stringval)
		prsr.AddOptionVal("-int", &intPresent, &intval)
		prsr.AddOptionVal("-float", &floatPresent, &floatval)
		prsr.AddOptionVal("-user", &userPresent, &user)
		prsr.AddOptionVal("-role", &rolePresent, &role)
		prsr.AddOptionVal("-channel", &channelPresent, &channel)
		prsr.AddOptionVal("-case", &casePresent, &infr)

		err, msg := prsr.Parse()
		if err != nil {
			bot.ReplyLog(m, fmt.Sprintf("%s: %s", err, msg))
			return nil
		}

		notes := []string{}

		if stringPresent {
			notes = append(notes, "-string got: "+stringval)
		}
		if intPresent {
			notes = append(notes, "-int got: "+strconv.Itoa(intval))
		}
		if floatPresent {
			notes = append(notes, fmt.Sprintf("-float got: %f", floatval))
		}
		if userPresent {
			notes = append(notes, fmt.Sprintf("-user got: user with ID %s, username %s", user.ID, user.Username))
		}
		if rolePresent {
			notes = append(notes, fmt.Sprintf("-role got: role with ID %s, name %s", role.ID, role.Name))
		}
		if channelPresent {
			notes = append(notes, fmt.Sprintf("-channel got: channel with ID %s, name %s, part of guild ID %s", channel.ID, channel.Name, channel.GuildID))
		}
		if casePresent {
			notes = append(notes, fmt.Sprintf("-case got: Case ID `%s`, on user %s, of type %s, reason %s", infr.CaseID, infr.UID, infr.InfractionType, infr.Reason))
		}

		notes = append(notes, "Remaining string: "+prsr.RemainingString())

		bot.ReplyLog(m, strings.Join(notes, "\n"))

		return nil
	}

	commands["permbits"] = func(bot *Bot, m *discordgo.Message, param string) error {
		channel, err := bot.Sess.GuildChannels(m.GuildID)

		if err != nil {
			return err
		}

		deniesDebug := []string{}

		for _, ch := range channel {
			if ch.ID == m.ChannelID {
				for _, i := range ch.PermissionOverwrites {
					permDebug := ""

					switch i.Type {
					case discordgo.PermissionOverwriteTypeMember:
						permDebug = "Member "
					case discordgo.PermissionOverwriteTypeRole:
						permDebug = "Role "
					}
					permDebug += i.ID + ": "

					permDebug += fmt.Sprintf("Allow `%d`, deny `%d`", i.Allow, i.Deny)

					deniesDebug = append(deniesDebug, permDebug)
				}
			}
		}

		bot.ReplyLog(m, strings.Join(deniesDebug, "\n"))

		return nil
	}

	commands["mutecheck"] = func(bot *Bot, m *discordgo.Message, param string) error {
		muteroleID := param

		muterole, err := bot.Sess.GuildRole(m.GuildID, muteroleID)
		if err != nil {
			return err
		}

		err = bot.SetupMuteRole(m.GuildID, muterole)
		if err != nil {
			return err
		}

		bot.ReplyLog(m, "Success")

		return nil
	}

	commands["config"] = func(bot *Bot, m *discordgo.Message, param string) error {
		// check if user is allowed to modify configuration
		isAuthorized := false

		allowedRolesStr, err := bot.QueryGuildConfig(m.GuildID, "config.allowed_roles")
		if err != nil {
			return err
		}

		isAuthorized = MatchesList(m.Member.Roles, allowedRolesStr)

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

		command := strings.SplitN(param, " ", 2)
		if len(command) < 2 {
			command = append(command, "")
		}
		subcommand, subparam := command[0], command[1]

		prsr := NewCommandParser(bot, m.GuildID, subparam)

		switch strings.ToLower(subcommand) {
		case "get", "query":
			prsr.Parse()

			var key string
			err, msg := prsr.ScanPos(&key)
			if err != nil {
				bot.ReplyLog(m, fmt.Sprintf("%s: %s", err, msg))
				return nil
			}

			value, err := bot.QueryGuildConfig(m.GuildID, key)
			if err != nil {
				return err
			}

			shownValue := strings.ReplaceAll(value, "`", "`\\``")
			bot.ReplyLog(m, "`"+key+"="+shownValue+"`")
			return nil

		case "set":
			roleMode := false
			userMode := false
			channelMode := false

			prsr.AddOption("-role", &roleMode)
			prsr.AddOption("-user", &userMode)
			prsr.AddOption("-channel", &channelMode)
			prsr.Parse()

			var key, value string
			err, msg := prsr.ScanPos(&key)
			if err != nil {
				bot.ReplyLog(m, fmt.Sprintf("%s: %s", err, msg))
				return nil
			}

			switch {
			case roleMode:
				var role *discordgo.Role
				ids := []string{}
				for {
					err, msg := prsr.ScanPos(&role)
					if err == ErrNoArguments {
						break
					}
					if err != nil {
						bot.ReplyLog(m, fmt.Sprintf("While parsing roles: %s", msg))
						return nil
					}
					ids = append(ids, role.ID)
				}

				value = strings.Join(ids, ", ")
			case userMode:
				var user *discordgo.User
				ids := []string{}
				for {
					err, msg := prsr.ScanPos(&user)
					if err == ErrNoArguments {
						break
					}
					if err != nil {
						bot.ReplyLog(m, fmt.Sprintf("While parsing users: %s", msg))
						return nil
					}
					ids = append(ids, user.ID)
				}

				value = strings.Join(ids, ", ")
			case channelMode:
				var channel *discordgo.Channel
				ids := []string{}
				for {
					err, msg := prsr.ScanPos(&channel)
					if err == ErrNoArguments {
						break
					}
					if err != nil {
						bot.ReplyLog(m, fmt.Sprintf("While parsing channels: %s", msg))
						return nil
					}
					ids = append(ids, channel.ID)
				}

				value = strings.Join(ids, ", ")

			default:
				value = prsr.RemainingString()
			}

			if strings.Contains(key, "`") {
				bot.ReplyLog(m, "Disallowed character found in key.")
				return nil
			}

			if err := bot.ModifyGuildConfig(m.GuildID, key, value); err != nil {
				return err
			}

			shownValue := strings.ReplaceAll(value, "`", "`\\``")
			bot.ReplyLog(m, "`"+key+"="+shownValue+"`")
			return nil

		case "unset", "delete", "del":
			prsr.Parse()

			var key string
			err, msg := prsr.ScanPos(&key)
			if err != nil {
				bot.ReplyLog(m, fmt.Sprintf("%s: %s", err, msg))
				return nil
			}

			res, err := bot.DB.Query("delete from guild_config where gid = :1 and key = :2", m.GuildID, key)
			if err != nil {
				return err
			}
			defer res.Close()

			res.Columns()

			bot.ReplyLog(m, "Key "+key+" unset.")

		case "view", "all":
			prsr.Parse()

			prefix := ""
			err, msg := prsr.ScanPos(&prefix)
			if err == ErrNoArguments {
				prefix = ""
			} else if err != nil {
				bot.ReplyLog(m, fmt.Sprintf("%s: %s", err, msg))
				return nil
			}

			res, err := bot.DB.Query("select key, value from guild_config where gid = :1", m.GuildID)
			if err != nil {
				return err
			}
			defer res.Close()

			shownConfigs := []string{}
			for res.Next() {
				if err := res.Err(); err != nil {
					return err
				}

				var key, value string
				if err := res.Scan(&key, &value); err != nil {
					return err
				}

				if !strings.HasPrefix(key, prefix) {
					continue
				}

				shownValue := strings.ReplaceAll(value, "```", "[''']")
				shownValue = strings.ReplaceAll(shownValue, "\\", "\\\\")
				shownValue = strings.ReplaceAll(shownValue, "\n", "\\n")
				shownConfig := key + "=" + shownValue

				shownConfigs = append(shownConfigs, shownConfig)
			}

			if len(shownConfigs) == 0 {
				bot.ReplyLog(m, "No configuration options are set.")
				return nil
			}

			bot.ReplyLog(m, "```\n"+strings.Join(shownConfigs, "\n")+"```")

			return nil

		}
		return nil
	}

	commands["editdiff"] = func(bot *Bot, m *discordgo.Message, param string) error {
		halves := strings.SplitN(param, ":", 2)
		firsthalf, secondhalf := strings.TrimSpace(halves[0]), strings.TrimSpace(halves[1])

		diff := GetEditDifference(firsthalf, secondhalf)

		bot.ReplyLog(m, "Old content: "+firsthalf+"\nNew content: "+secondhalf+"\nDifference:\n"+strings.Join(diff, "\n"))
		return nil
	}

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
	commands["list-infractions"] = func(bot *Bot, m *discordgo.Message, param string) error {
		prsr := NewCommandParser(bot, m.GuildID, param)

		err, msg := prsr.Parse()
		if err != nil {
			bot.ReplyLog(m, fmt.Sprintf("%s: %s", err, msg))
			return nil
		}

		var user *discordgo.User = nil

		err, msg = prsr.ScanPos(&user)
		if err != nil {
			bot.ReplyLog(m, fmt.Sprintf("%s: %s", err, msg))
			return nil
		}

		uid := user.ID

		res, err := bot.DB.Query("select caseid from infractions where gid = :1 and uid = :2", m.GuildID, uid)
		if err != nil {
			return err
		}
		defer res.Close()

		cases := []string{}

		for res.Next() {
			if err := res.Err(); err != nil {
				return err
			}

			var caseid string
			if err := res.Scan(&caseid); err != nil {
				return err
			}

			cases = append(cases, caseid)
		}

		infractions := []*Infraction{}
		for _, caseid := range cases {
			infr, err := bot.GetInfractionByCaseID(m.GuildID, caseid)
			if err != nil {
				return err
			}

			infractions = append(infractions, infr)
		}

		slices.SortFunc(infractions, func(i1 *Infraction, i2 *Infraction) int {
			return i1.Timestamp.Compare(i2.Timestamp)
		})

		shownInfractions := []string{}
		n := 0
		looped := false
		for _, infr := range infractions {
			shownInfraction := fmt.Sprintf("`%s`: %s", infr.CaseID, infr.InfractionType)
			infos := []string{}
			if infr.Reason != "" {
				shownInfraction += ", reason: " + infr.Reason
			}
			if infr.ChannelID != "" {
				infos = append(infos, "in <#"+infr.ChannelID+">")
			}
			if infr.ModeratorUID != "" {
				infos = append(infos, fmt.Sprintf("by <@%s>", infr.ModeratorUID))
			}

			if bot.Sess.Mode == discordgo.ModeDiscord {
				shownInfraction += "\n-# _  _🛈  "
			} else {
				shownInfraction += "\n-# 🛈  "

			}
			if len(infos) > 0 {
				shownInfraction += strings.Join(infos, ", ")
				shownInfraction += " "
			}
			shownInfraction += fmt.Sprintf("(<t:%d:s>)", infr.Timestamp.Unix())

			if n+len(shownInfraction) > 2000 {
				_, err = bot.Sess.ChannelMessageSendComplex(m.ChannelID, &discordgo.MessageSend{
					Reference: m.Reference(),
					AllowedMentions: &discordgo.MessageAllowedMentions{
						Parse: []discordgo.AllowedMentionType{},
					},
					Content: strings.Join(shownInfractions, "\n"),
				})
				looped = true
				shownInfractions = []string{}
				n = 0
			}

			shownInfractions = append(shownInfractions, shownInfraction)
			n += len(shownInfraction) + 1
		}

		if len(shownInfractions) == 0 && !looped {
			bot.ReplyLog(m, "That user has no infractions.")
			return nil
		}

		_, err = bot.Sess.ChannelMessageSendComplex(m.ChannelID, &discordgo.MessageSend{
			Reference: m.Reference(),
			AllowedMentions: &discordgo.MessageAllowedMentions{
				Parse: []discordgo.AllowedMentionType{},
			},
			Content: strings.Join(shownInfractions, "\n"),
		})

		return err
	}
}
