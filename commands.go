package main

import (
	"strings"

	"github.com/graysus/discordgo"
)

func AddCommands() {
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
}
