package main

import (
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/graysus/discordgo"
)

type CommandParser struct {
	Bot          *Bot
	Flags        []CommandFlag
	GuildContext string

	param       string
	positionals []string
}

type CommandFlag struct {
	Name     string
	Required bool
	Present  *bool
	Output   any
}

var ErrTypeNotFound = errors.New("Type not found")
var ErrInvalidValue = errors.New("Invalid or missing parameter")
var ErrNoArguments = errors.New("No arguments left")

func NewCommandParser(bot *Bot, guildContext string, param string) *CommandParser {
	return &CommandParser{
		Flags:        []CommandFlag{},
		GuildContext: guildContext,
		Bot:          bot,

		param:       param,
		positionals: []string{},
	}
}

func (cmd *CommandParser) AddFlag(flag CommandFlag) {
	cmd.Flags = append(cmd.Flags, flag)
}

func (cmd *CommandParser) AddOption(name string, present *bool) {
	cmd.AddFlag(CommandFlag{Name: name, Required: false, Present: present, Output: nil})
}

func (cmd *CommandParser) AddOptionVal(name string, present *bool, value any) {
	cmd.AddFlag(CommandFlag{Name: name, Required: false, Present: present, Output: value})
}

func (cmd *CommandParser) ScanPos(output any) (error, string) {
	if len(cmd.positionals) == 0 {
		return ErrNoArguments, "No arguments left"
	}

	pos := cmd.positionals[0]
	cmd.positionals = cmd.positionals[1:]
	return ScanValue(cmd.Bot, pos, cmd.GuildContext, output)
}

func (cmd *CommandParser) RemainingString() string {
	return strings.Join(cmd.positionals, " ")
}

func (cmd *CommandParser) Parse() (err error, msg string) {
	err, msg = nil, ""

	for n := 0; n < len(cmd.param); {
		// parse one word
		n += cmd.SkipSpace(n)

		if n >= len(cmd.param) {
			break
		}

		end := strings.Index(cmd.param[n:], " ")
		if end == -1 {
			end = len(cmd.param) - n
		}

		word := cmd.param[n : n+end]
		flagFound := false

		for _, flag := range cmd.Flags {
			if word != flag.Name {
				continue
			}
			flagFound = true
			*flag.Present = true

			n += end + 1

			if flag.Output == nil {
				break
			}

			if n >= len(cmd.param) {
				return ErrInvalidValue, "Flag " + flag.Name + "expects value"
			}

			incn, tk, err, msg := cmd.ParseToken(n)
			if err != nil {
				return err, msg
			}
			n += incn
			n += cmd.SkipSpace(n)

			err, msg = ScanValue(cmd.Bot, tk, cmd.GuildContext, flag.Output)
			if err != nil {
				return err, msg
			}
		}

		if flagFound {
			continue
		}

		incn, tk, err, msg := cmd.ParseToken(n)
		if err != nil {
			return err, msg
		}

		n += incn
		cmd.positionals = append(cmd.positionals, tk)
	}

	return
}

func (cmd *CommandParser) ParseToken(n int) (int, string, error, string) {
	if n >= len(cmd.param) {
		return 0, "", nil, ""
	}

	switch cmd.param[n : n+1] {
	case "\"", "'":
		return parseString(cmd.param, n)
	case "`":
		incn, tk, err, msg := parseString(cmd.param, n)
		if err == nil {
			tk = "`" + tk + "`"
		}
		return incn, tk, err, msg
	}

	// parse one word
	end := strings.Index(cmd.param[n:], " ")
	if end == -1 {
		end = len(cmd.param) - n
	}

	word := cmd.param[n : n+end]

	return len(word), word, nil, ""
}

func parseString(x string, n int) (int, string, error, string) {
	origN := n
	quot := ""
	switch x[n : n+1] {
	case "\"", "'", "`":
		quot = x[n : n+1]
	}

	if quot == "" {
		return 0, "", nil, ""
	}

	n += len(quot)

	val := ""

	// parse quotes
	backslashMode := false
	for n < len(x) && quot != "" {
		if backslashMode {
			cur := x[n : n+1]
			if quot == "`" && cur == "`" {
				// rerun to break out of string
				val += "\\"
				backslashMode = false
				continue
			}

			switch cur {
			case "\"", "'", "`", "\\":
				val += cur
				n++
			case "n":
				val += "\n"
				n++
			}
			backslashMode = false
		} else if x[n:n+1] == quot {
			n++
			return n - origN, val, nil, ""
		} else if x[n:n+1] == "\\" {
			backslashMode = true
			n++
		} else {
			val += x[n : n+1]
			n++
		}
	}
	return 0, "", ErrInvalidValue, "Unterminated quotes"
}

func (cmd *CommandParser) SkipSpace(n int) int {
	incn := 0
	for n+incn < len(cmd.param) && strings.TrimSpace(cmd.param[n+incn:n+incn+1]) == "" {
		incn++
	}
	return incn
}

func ScanValue(bot *Bot, input string, guildContext string, outputA any) (error, string) {
	switch output := outputA.(type) {
	case *string:
		*output = input
	case *bool:
		switch input {
		case "true":
			*output = true
		case "false":
			*output = false
		default:
			return ErrInvalidValue, "input should be true or false, got " + input
		}
	case *int:
		numval, err := strconv.Atoi(input)
		if err != nil {
			return ErrInvalidValue, "expected integer but got " + input
		}
		*output = numval
	case *float64:
		val, err := strconv.ParseFloat(input, 64)
		if err != nil {
			return ErrInvalidValue, "expected float value but got " + input
		}
		*output = val
	case *float32:
		val, err := strconv.ParseFloat(input, 32)
		if err != nil {
			return ErrInvalidValue, "expected float value but got " + input
		}
		*output = float32(val)
	case **discordgo.User:
		if val, ok := strings.CutSuffix(input, ">"); ok && strings.HasPrefix(input, "<@") {
			// Method 1. User mention
			val, _ = strings.CutPrefix(val, "<@") // always ok
			val, _ = strings.CutPrefix(val, "!")  // doesn't matter if ok

			if !IsSnowflake(val) {
				return ErrInvalidValue, "Bad user mention: " + input
			}

			u, err := bot.Sess.User(val)
			if err != nil {
				// assume user does not exist
				return ErrInvalidValue, "User could not be found"
			}
			*output = u
		} else if IsSnowflake(input) {
			// Method 2. User ID
			u, err := bot.Sess.User(input)
			if err != nil {
				// assume user does not exist
				return ErrInvalidValue, "User could not be found"
			}
			*output = u
		} else if guildContext != "" {
			// Method 3. Username
			nonePassed := true

			if nonePassed && bot.Sess.Mode != discordgo.ModeFluxer {
				mems, err := bot.Sess.GuildMembersSearch(guildContext, input, 25)
				if err != nil {
					return err, ""
				}

				for _, i := range mems {
					if i.User.Username == input {
						*output = i.User
						nonePassed = false
					}
				}
			}

			if nonePassed {
				return ErrInvalidValue, "could not find user with name " + input
			}
		} else {
			return ErrInvalidValue, "expected user but found " + input
		}
	case **discordgo.Role:
		if guildContext == "" {
			return ErrInvalidValue, "cannot take a role parameter outside of a guild"
		}
		if val, ok := strings.CutSuffix(input, ">"); ok && strings.HasPrefix(input, "<@&") {
			// Method 1. Role mention
			// (The worst method)
			val, _ = strings.CutPrefix(val, "<@&") // always ok

			if !IsSnowflake(val) {
				return ErrInvalidValue, "Bad role mention: " + input
			}

			u, err := bot.Sess.State.Role(guildContext, val)
			if err == discordgo.ErrStateNotFound {
				u, err = bot.Sess.GuildRole(guildContext, val)
			}
			if err != nil {
				// assume role does not exist
				return ErrInvalidValue, "Role could not be found"
			}
			*output = u
		} else if IsSnowflake(input) {
			// Method 2. User ID
			u, err := bot.Sess.State.Role(guildContext, input)
			if err == discordgo.ErrStateNotFound {
				u, err = bot.Sess.GuildRole(guildContext, input)
			}
			if err != nil {
				// assume user does not exist
				return ErrInvalidValue, "Role could not be found"
			}
			*output = u
		} else {
			// Method 3. Role name
			*output = nil
			var roles []*discordgo.Role = nil

			gld, err := bot.Sess.State.Guild(guildContext)

			if err == discordgo.ErrStateNotFound {
				err = nil
			} else if err != nil {
				return err, ""
			} else {
				roles = gld.Roles
			}

			if roles == nil {
				roles, err = bot.Sess.GuildRoles(guildContext)
				if err != nil {
					return err, ""
				}
			}
			if err != nil {
				return err, ""
			}

			for _, i := range roles {
				if i.Name == input {
					*output = i
				}
			}

			if *output == nil {
				return ErrInvalidValue, "could not find role with name " + input
			}
		}
	case **discordgo.Channel:
		if val, ok := strings.CutSuffix(input, ">"); ok && strings.HasPrefix(input, "<#") {
			// Method 1. Channel mention
			val, _ = strings.CutPrefix(val, "<#") // always ok
			val, _ = strings.CutPrefix(val, "!")  // doesn't matter if ok

			if !IsSnowflake(val) {
				return ErrInvalidValue, "Bad channel mention: " + input
			}

			u, err := bot.Sess.State.Channel(val)
			if err == discordgo.ErrStateNotFound {
				u, err = bot.Sess.Channel(val)
			}
			if err != nil {
				// assume role does not exist
				return ErrInvalidValue, "Channel could not be found"
			}
			*output = u
		} else if IsSnowflake(input) {
			// Method 2. Channel ID
			u, err := bot.Sess.State.Channel(input)
			if err == discordgo.ErrStateNotFound {
				u, err = bot.Sess.Channel(input)
			}
			if err != nil {
				// assume user does not exist
				return ErrInvalidValue, "Channel could not be found"
			}
			*output = u
		} else if guildContext != "" {
			// Method 3. Channel name
			// TODO: omit channels that the author does not have access to
			*output = nil
			var channels []*discordgo.Channel = nil

			gld, err := bot.Sess.State.Guild(guildContext)

			if err == discordgo.ErrStateNotFound {
				err = nil
			} else if err != nil {
				return err, ""
			} else {
				channels = gld.Channels
			}

			if channels == nil {
				channels, err = bot.Sess.GuildChannels(guildContext)
				if err != nil {
					return err, ""
				}
			}
			if err != nil {
				return err, ""
			}

			for _, i := range channels {
				if i.Name == input {
					*output = i
				}
			}

			if *output == nil {
				return ErrInvalidValue, "could not find channel with name " + input
			}
		} else {
			return ErrInvalidValue, "expected channel but found " + input
		}
	case **Infraction:
		infr, err := bot.GetInfractionByCaseID(guildContext, input)
		if err != nil {
			return err, ""
		}
		if infr == nil {
			return ErrInvalidValue, "Case does not exist"
		}
		*output = infr
	case *time.Duration:
		dur, err := time.ParseDuration(input)
		if err != nil {
			return ErrInvalidValue, "Bad duration: " + err.Error()
		}
		*output = dur
	}

	return nil, ""
}
