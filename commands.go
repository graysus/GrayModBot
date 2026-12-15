package main

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/graysus/discordgo"
)

func AddCommands() {
	AddConfigurator()
	commands["hello"] = func(bot *Bot, m *discordgo.Message, param string) error {
		bot.ReplyLog(m, "Hello, world!")
		return nil
	}
	commands["set"] = func(bot *Bot, m *discordgo.Message, param string) error {
		command := strings.SplitN(param, " ", 2)
		key, value := command[0], command[1]

		res, err := bot.DB.Query("replace into messages (key, value) values (:1, :2)", key, value)
		if err != nil {
			return err
		}
		defer res.Close()

		res.Columns()
		return nil
	}
	commands["get"] = func(bot *Bot, m *discordgo.Message, param string) error {
		res, err := bot.DB.Query("select value from messages where key = :1", param)
		if err != nil {
			return err
		}
		defer res.Close()

		if !res.Next() {
			bot.ReplyLog(m, "No such message")
			return nil
		}

		var msg string
		if err := res.Scan(&msg); err != nil {
			return err
		}

		_, err = bot.Reply(m, msg)
		return err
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

		bot.ReplyLog(m, "Success lmao")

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

		switch strings.ToLower(subcommand) {
		case "get", "query":
			key := subparam

			res, err := bot.DB.Query("select value from guild_config where gid = :1 and key = :2", m.GuildID, key)
			if err != nil {
				return err
			}
			defer res.Close()

			if !res.Next() {
				bot.ReplyLog(m, "Configuration value is unset.")
				return nil
			}

			var value string
			if err := res.Scan(&value); err != nil {
				return err
			}

			shownValue := strings.ReplaceAll(value, "`", "`\\``")
			bot.ReplyLog(m, "`"+key+"="+shownValue+"`")
			return nil

		case "set":
			subparams := strings.SplitN(subparam, " ", 2)
			key, value := subparams[0], subparams[1]

			if strings.Contains(key, "`") {
				bot.ReplyLog(m, "Disallowed character found in key.")
				return nil
			}

			res, err := bot.DB.Query("replace into guild_config (gid, key, value) values (:1, :2, :3)", m.GuildID, key, value)
			if err != nil {
				return err
			}
			defer res.Close()

			res.Columns()

			shownValue := strings.ReplaceAll(value, "`", "`\\``")
			bot.ReplyLog(m, "`"+key+"="+shownValue+"`")
			return nil

		case "unset", "delete", "del":
			key := subparam

			res, err := bot.DB.Query("delete from guild_config where gid = :1 and key = :2", m.GuildID, key)
			if err != nil {
				return err
			}
			defer res.Close()

			res.Columns()

			bot.ReplyLog(m, "Key "+key+" unset.")

		case "view", "all":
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
	commands["ban"] = func(bot *Bot, m *discordgo.Message, param string) error {
		isAuthorized := false
		messagePurge := 7
		numSeconds := -1
		soft := false

		if strings.HasPrefix(param, "save ") {
			param, _ = strings.CutPrefix(param, "save ")
			messagePurge = 0
		}

		if strings.HasPrefix(param, "soft ") {
			param, _ = strings.CutPrefix(param, "soft ")
			soft = true
		}

		if strings.HasPrefix(param, "days:") {
			var numDaysS string
			param, _ = strings.CutPrefix(param, "days:")
			x := strings.SplitN(param, " ", 2)
			numDaysS, param = x[0], x[1]
			numDays, err := strconv.Atoi(numDaysS)
			if err == nil {
				numSeconds = numDays * 86400
			}
		}
		if strings.HasPrefix(param, "seconds:") {
			var numSecondsS string
			param, _ = strings.CutPrefix(param, "seconds:")
			x := strings.SplitN(param, " ", 2)
			numSecondsS, param = x[0], x[1]
			numSecondsN, err := strconv.Atoi(numSecondsS)
			if err == nil {
				numSeconds = numSecondsN
			}
		}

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

		subparams := strings.SplitN(param, " ", 2)
		uid, reason := subparams[0], subparams[1]

		userObj, err := bot.Sess.User(uid)
		if err != nil {
			return err
		}

		username := userObj.Username

		var caseid string

		if soft {
			caseid, err = bot.CreateSoftban(&Infraction{
				GID: m.GuildID,
				UID: uid,

				Reason:       reason,
				ModeratorUID: m.Author.ID,
				ChannelID:    m.ChannelID,
			}, false, messagePurge)
		} else if numSeconds >= 0 {
			caseid, err = bot.CreateTempBan(&Infraction{
				GID: m.GuildID,
				UID: uid,

				Reason:       reason,
				ModeratorUID: m.Author.ID,
				ChannelID:    m.ChannelID,
			}, false, messagePurge, time.Duration(numSeconds)*time.Second)
		} else {
			caseid, err = bot.CreateBan(&Infraction{
				GID: m.GuildID,
				UID: uid,

				Reason:       reason,
				ModeratorUID: m.Author.ID,
				ChannelID:    m.ChannelID,
			}, false, messagePurge)
		}

		if err != nil {
			bot.ReplyLog(m, "Failed to ban user")
			return err
		}

		if soft {
			bot.ReplyLog(m, "Softbanned user "+username+" (`"+uid+"`)\nCase ID: `"+caseid+"`")
		} else {
			bot.ReplyLog(m, "Banned user "+username+" (`"+uid+"`)\nCase ID: `"+caseid+"`")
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
	commands["unban"] = func(bot *Bot, m *discordgo.Message, param string) error {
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

		subparams := strings.SplitN(param, " ", 2)
		uid, reason := subparams[0], subparams[1]

		userObj, err := bot.Sess.User(uid)
		if err != nil {
			return err
		}

		username := userObj.Username

		caseid, err := bot.CreateUnban(&Infraction{
			GID: m.GuildID,
			UID: uid,

			Reason:       reason,
			ModeratorUID: m.Author.ID,
			ChannelID:    m.ChannelID,
		}, false)

		if err != nil {
			bot.ReplyLog(m, "Failed to unban user")
			return err
		}

		bot.ReplyLog(m, "Unbanned user "+username+" (`"+uid+"`)\nCase ID: `"+caseid+"`")

		return nil
	}
	commands["warn"] = func(bot *Bot, m *discordgo.Message, param string) error {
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

		subparams := strings.SplitN(param, " ", 2)
		uid, reason := subparams[0], subparams[1]

		userObj, err := bot.Sess.User(uid)
		if err != nil {
			return err
		}

		username := userObj.Username

		caseid, err := bot.CreateWarn(&Infraction{
			GID: m.GuildID,
			UID: uid,

			Reason:       reason,
			ModeratorUID: m.Author.ID,
			ChannelID:    m.ChannelID,
		}, false)

		if err != nil {
			bot.ReplyLog(m, "Failed to warn user")
			return err
		}

		bot.ReplyLog(m, "Warned user "+username+" (`"+uid+"`)\nCase ID: `"+caseid+"`")

		return nil
	}
	commands["note"] = func(bot *Bot, m *discordgo.Message, param string) error {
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

		subparams := strings.SplitN(param, " ", 2)
		uid, reason := subparams[0], subparams[1]

		userObj, err := bot.Sess.User(uid)
		if err != nil {
			return err
		}

		username := userObj.Username

		caseid, err := bot.CreateNote(&Infraction{
			GID: m.GuildID,
			UID: uid,

			Reason:       reason,
			ModeratorUID: m.Author.ID,
			ChannelID:    m.ChannelID,
		}, false)

		if err != nil {
			bot.ReplyLog(m, "Failed to note user")
			return err
		}

		bot.ReplyLog(m, "Noted user "+username+" (`"+uid+"`)\nCase ID: `"+caseid+"`")

		return nil
	}
	commands["kick"] = func(bot *Bot, m *discordgo.Message, param string) error {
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

		subparams := strings.SplitN(param, " ", 2)
		uid, reason := subparams[0], subparams[1]

		userObj, err := bot.Sess.User(uid)
		if err != nil {
			return err
		}

		username := userObj.Username

		caseid, err := bot.CreateKick(&Infraction{
			GID: m.GuildID,
			UID: uid,

			Reason:       reason,
			ModeratorUID: m.Author.ID,
			ChannelID:    m.ChannelID,
		}, false)

		if err != nil {
			bot.ReplyLog(m, "Failed to kick user")
			return err
		}

		bot.ReplyLog(m, "Kicked user "+username+" (`"+uid+"`)\nCase ID: `"+caseid+"`")

		return nil
	}
	commands["bonk"] = func(bot *Bot, m *discordgo.Message, param string) error {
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

		subparams := strings.SplitN(param, " ", 3)
		uid, durationS, reason := subparams[0], subparams[1], subparams[2]

		duration, err := strconv.Atoi(durationS)
		if err != nil {
			// Blame the user as always
			bot.ReplyLog(m, "Invalid duration.")
			return nil
		}

		userObj, err := bot.Sess.User(uid)
		if err != nil {
			return err
		}

		username := userObj.Username

		caseid, err := bot.CreateBonk(&Infraction{
			GID: m.GuildID,
			UID: uid,

			Reason:       reason,
			ModeratorUID: m.Author.ID,
			ChannelID:    m.ChannelID,
		}, false, time.Duration(duration)*time.Second)

		if err != nil {
			bot.ReplyLog(m, "Failed to bonk user")
			return err
		}

		bot.ReplyLog(m, "Bonked user "+username+" (`"+uid+"`)\nCase ID: `"+caseid+"`")

		return nil
	}
	commands["list-infractions"] = func(bot *Bot, m *discordgo.Message, param string) error {
		uid := strings.TrimSpace(param)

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
			return int(i1.Timestamp - i2.Timestamp)
		})

		shownInfractions := []string{}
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
			shownInfraction += fmt.Sprintf("(<t:%d:s>)", infr.Timestamp/1000)

			shownInfractions = append(shownInfractions, shownInfraction)
		}

		if len(shownInfractions) == 0 {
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
