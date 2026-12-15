package main

// TODO (for all multiselects): Handle if number of selected options is over 25

import (
	"log"
	"strconv"
	"strings"

	"github.com/graysus/discordgo"
)

var tabs = []ConfigTab{ConfigTabGeneral{}, ConfigTabHoneypot{}, ConfigTabLogging{}}

type ConfigTabData struct {
	ID, Label, Emoji string
}

type ConfigTab interface {
	Data() ConfigTabData
	Body(bot *Bot, cfg *ConfigView) []discordgo.MessageComponent
	OnComponent(bot *Bot, cfg *ConfigView, event *discordgo.InteractionCreate, data *discordgo.MessageComponentInteractionData)
	ModifyEmbed(embed *discordgo.MessageEmbed, bot *Bot, cfg *ConfigView)
}

// General tab
type ConfigTabGeneral struct{ ConfigTab }

func (h ConfigTabGeneral) Data() ConfigTabData {
	return ConfigTabData{
		ID:    "general",
		Label: "General",
		Emoji: "🤖",
	}
}

func (h ConfigTabGeneral) ModifyEmbed(embed *discordgo.MessageEmbed, bot *Bot, cfg *ConfigView) {
	// Allowed config roles
	allowedConfigRoles, err := bot.QueryGuildConfig(cfg.msg.GuildID, "config.allowed_roles")
	if err != nil {
		log.Printf("Error querying guild config: %s\n", err)
		allowedConfigRoles = "error"
	}

	embed.Fields = append(embed.Fields, &discordgo.MessageEmbedField{
		Name: "Bot admin roles",
		Value: "-# Roles that are allowed to change configuration.\n" +
			"-# Note that admins and the owner are always able to modify configuration.\n" +
			"`mb!config set config.allowed_roles -role <roles>`\n\n" +
			"Example value: `@Admin / 1581081027697319976, @Config access / 1581081053987213472`\n" +
			"Current value: `" + allowedConfigRoles + "`",
	})
}

func (h ConfigTabGeneral) Body(bot *Bot, cfg *ConfigView) []discordgo.MessageComponent {
	zero := 0

	// Allowed config roles
	allowedConfigRoles, err := bot.QueryGuildConfig(cfg.msg.GuildID, "config.allowed_roles")
	if err != nil {
		log.Printf("Error querying guild config: %s\n", err)
		allowedConfigRoles = ""
	}
	allowedConfigRoles = strings.TrimSpace(allowedConfigRoles)

	adminRoleSelect := discordgo.SelectMenu{
		MenuType:  discordgo.RoleSelectMenu,
		CustomID:  "configurator-content-config-roles",
		MinValues: &zero,
		MaxValues: 25,
	}

	for _, i := range CommaSnowflakeList(allowedConfigRoles) {
		adminRoleSelect.DefaultValues = append(adminRoleSelect.DefaultValues, discordgo.SelectMenuDefaultValue{
			ID:   i,
			Type: discordgo.SelectMenuDefaultValueRole,
		})
	}

	return []discordgo.MessageComponent{
		discordgo.TextDisplay{
			Content: "Bot admin roles\n-# Roles that are allowed to change configuration.\n-# Note that admins and the owner are always able to modify configuration.",
		},
		discordgo.ActionsRow{
			Components: []discordgo.MessageComponent{
				adminRoleSelect,
			},
		},
	}
}
func (h ConfigTabGeneral) OnComponent(bot *Bot, cfg *ConfigView, event *discordgo.InteractionCreate, data *discordgo.MessageComponentInteractionData) {
	if data.CustomID == "configurator-content-config-roles" {
		roles := strings.Join(data.Values, ",")
		err := bot.ModifyGuildConfig(event.GuildID, "config.allowed_roles", roles)
		if err != nil {
			log.Printf("Error modifying guild config: %s\n", err)
			return
		}
		cfg.SendRefreshInteraction(bot, event.Interaction)
	}
}

// Honeypot tab
type ConfigTabHoneypot struct{ ConfigTab }

func (h ConfigTabHoneypot) Data() ConfigTabData {
	return ConfigTabData{
		ID:    "honeypot",
		Label: "Honeypot",
		Emoji: "🍯",
	}
}

func (h ConfigTabHoneypot) ModifyEmbed(embed *discordgo.MessageEmbed, bot *Bot, cfg *ConfigView) {
	// Honeypot channel
	honeypotChannel, err := bot.QueryGuildConfig(cfg.msg.GuildID, "honeypot.channel")
	if err != nil {
		log.Printf("Error querying guild config: %s\n", err)
		honeypotChannel = "error"
	}

	embed.Fields = append(embed.Fields, &discordgo.MessageEmbedField{
		Name: "Honeypot channel",
		Value: "-# The channel for the honeypot\n" +
			"`mb!config set honeypot.channel -channel <channel>`\n\n" +
			"Example value: `#honeypot / 1581080861628043355`\n" +
			"Current value: `" + honeypotChannel + "`",
	})

	// Allowed honeypot roles
	allowedHoneypotRoles, err := bot.QueryGuildConfig(cfg.msg.GuildID, "honeypot.allowed_roles")
	if err != nil {
		log.Printf("Error querying guild config: %s\n", err)
		allowedHoneypotRoles = "error"
	}

	embed.Fields = append(embed.Fields, &discordgo.MessageEmbedField{
		Name: "Bypass roles",
		Value: "-# Roles exempt from the honeypot\n" +
			"-# Note that admins and the owner are exempt.\n" +
			"`mb!config set honeypot.allowed_roles -role <roles>`\n\n" +
			"Example value: `@Admin / 1581081027697319976, @Moderator / 1581081053987213472`\n" +
			"Current value: `" + allowedHoneypotRoles + "`",
	})

	// Honeypot channel
	actionToTake, err := bot.QueryGuildConfig(cfg.msg.GuildID, "honeypot.action")
	if err != nil {
		log.Printf("Error querying guild config: %s\n", err)
		actionToTake = "error"
	}

	embed.Fields = append(embed.Fields, &discordgo.MessageEmbedField{
		Name: "Honeypot action",
		Value: "-# The action to take against the user.\n" +
			"`mb!config set honeypot.action <action>`\n" +
			"`<action>` is one of: `send_message`, `kick`, `ban`, `softban`.\n\n" +
			"Current value: `" + actionToTake + "`",
	})

	// Purge message days
	purgeMessageDays, err := bot.QueryGuildConfig(cfg.msg.GuildID, "honeypot.delete_message_days")
	if err != nil {
		log.Printf("Error querying guild config: %s\n", err)
		purgeMessageDays = "error"
	}

	embed.Fields = append(embed.Fields, &discordgo.MessageEmbedField{
		Name: "Purge messages",
		Value: "-# The number of days worth of messages to purge.\n" +
			"-# This value only affects the `ban` and `softban` actions.\n" +
			"`mb!config set honeypot.delete_message_days <days>`\n" +
			"`<days>` is a number between 0 and 7.\n\n" +
			"Current value: `" + purgeMessageDays + "`",
	})

	// Send message
	sendMessageValue, err := bot.QueryGuildConfig(cfg.msg.GuildID, "honeypot.message")
	if err != nil {
		log.Printf("Error querying guild config: %s\n", err)
		sendMessageValue = "error"
	}

	embed.Fields = append(embed.Fields, &discordgo.MessageEmbedField{
		Name: "Message to send",
		Value: "-# The message to send in the honeypot channel when triggered.\n" +
			"-# This value only affects the `send_message` action.\n" +
			"`mb!config set honeypot.message <message>`\n" +
			"`<message>` is the message to send, with no quotes.\n\n" +
			"Current value: `" + sendMessageValue + "`",
	})
}
func (h ConfigTabHoneypot) Body(bot *Bot, cfg *ConfigView) []discordgo.MessageComponent {
	cmpts := []discordgo.MessageComponent{}

	// Honeypot select
	honeypotChannelID, err := bot.QueryGuildConfig(cfg.msg.GuildID, "honeypot.channel")
	if err != nil {
		log.Printf("Error querying guild config: %s\n", err)
		honeypotChannelID = ""
	}
	honeypotChannelID = strings.TrimSpace(honeypotChannelID)

	zero := 0
	honeypotSelect := discordgo.SelectMenu{
		MenuType:      discordgo.ChannelSelectMenu,
		CustomID:      "configurator-content-honeypot-select",
		MinValues:     &zero,
		ChannelTypes:  []discordgo.ChannelType{discordgo.ChannelTypeGuildText},
		DefaultValues: []discordgo.SelectMenuDefaultValue{},
	}

	if IsSnowflake(honeypotChannelID) {
		honeypotSelect.DefaultValues = append(honeypotSelect.DefaultValues, discordgo.SelectMenuDefaultValue{
			ID:   honeypotChannelID,
			Type: discordgo.SelectMenuDefaultValueChannel,
		})
	}

	cmpts = append(cmpts,
		discordgo.TextDisplay{
			Content: "Honeypot channel\n-# Choose the channel for the honeypot.",
		},
		discordgo.ActionsRow{
			Components: []discordgo.MessageComponent{
				honeypotSelect,
			},
		})

	if honeypotChannelID == "" {
		// Hide other config options
		return cmpts
	}

	// Bypass roles select
	roleBypassIDList, err := bot.QueryGuildConfig(cfg.msg.GuildID, "honeypot.allowed_roles")
	if err != nil {
		log.Printf("Error querying guild config: %s\n", err)
		roleBypassIDList = ""
	}
	roleBypassIDList = strings.TrimSpace(roleBypassIDList)

	roleBypassSelect := discordgo.SelectMenu{
		MenuType:  discordgo.RoleSelectMenu,
		CustomID:  "configurator-content-role-bypass-select",
		MinValues: &zero,
		MaxValues: 25,
	}

	for _, i := range CommaSnowflakeList(roleBypassIDList) {
		roleBypassSelect.DefaultValues = append(roleBypassSelect.DefaultValues, discordgo.SelectMenuDefaultValue{
			ID:   i,
			Type: discordgo.SelectMenuDefaultValueRole,
		})
	}

	// Action select
	honeypotAction, err := bot.QueryGuildConfig(cfg.msg.GuildID, "honeypot.action")
	if err != nil {
		log.Printf("Error querying guild config: %s\n", err)
		roleBypassIDList = ""
	}
	honeypotAction = strings.TrimSpace(honeypotAction)

	actionSelect := discordgo.SelectMenu{
		CustomID: "configurator-content-action-select",
		Options: []discordgo.SelectMenuOption{
			{
				Label:   "Send a message in honeypot",
				Value:   "send_message",
				Default: honeypotAction == "send_message",
			},
			{
				Label:   "Kick user",
				Value:   "kick",
				Default: honeypotAction == "kick",
			},
			{
				Label:   "Permanently ban user",
				Value:   "ban",
				Default: honeypotAction == "ban",
			},
			{
				Label:   "Softban user",
				Value:   "softban",
				Default: honeypotAction == "softban",
			},
		},
	}

	cmpts = append(cmpts,
		discordgo.TextDisplay{
			Content: "Bypass roles\n-# Choose the roles that can bypass the honeypot.",
		},
		discordgo.ActionsRow{
			Components: []discordgo.MessageComponent{
				roleBypassSelect,
			},
		},
		discordgo.TextDisplay{
			Content: "Honeypot action\n-# Choose the action to take against the user.",
		},
		discordgo.ActionsRow{
			Components: []discordgo.MessageComponent{
				actionSelect,
			},
		})

	if honeypotAction == "ban" || honeypotAction == "softban" {
		// Number of days input
		deleteMessageDays, err := bot.QueryGuildConfig(cfg.msg.GuildID, "honeypot.delete_message_days")
		if err != nil {
			log.Printf("Error querying guild config: %s\n", err)
			deleteMessageDays = ""
		}
		deleteMessageDays = strings.TrimSpace(deleteMessageDays)

		cmpts = append(cmpts,
			discordgo.TextDisplay{
				Content: "Purge messages\n-# When a user is banned by honeypot, choose how many days of their messages should be purged.",
			},
			discordgo.ActionsRow{
				Components: []discordgo.MessageComponent{
					discordgo.Button{
						Emoji: &discordgo.ComponentEmoji{
							Name: "✏️",
						},
						Style:    discordgo.SecondaryButton,
						Label:    deleteMessageDays,
						CustomID: "configurator-content-edit-purge",
					},
				},
			})

	}
	if honeypotAction == "send_message" {
		// Message input
		messageToSend, err := bot.QueryGuildConfig(cfg.msg.GuildID, "honeypot.message")
		if err != nil {
			log.Printf("Error querying guild config: %s\n", err)
			messageToSend = ""
		}
		messageToSend = strings.TrimSpace(messageToSend)

		cmpts = append(cmpts,
			discordgo.TextDisplay{
				Content: "Honeypot message\n-# Configure the message to send when the user triggers the honeypot.",
			},
			discordgo.ActionsRow{
				Components: []discordgo.MessageComponent{
					discordgo.Button{
						Emoji: &discordgo.ComponentEmoji{
							Name: "✏️",
						},
						Style:    discordgo.SecondaryButton,
						Label:    "Edit message",
						CustomID: "configurator-content-edit-message",
					},
				},
			})
	}

	return cmpts
}
func (h ConfigTabHoneypot) OnComponent(bot *Bot, cfg *ConfigView, event *discordgo.InteractionCreate, data *discordgo.MessageComponentInteractionData) {
	if data.CustomID == "configurator-content-honeypot-select" {
		chnl := ""
		if len(data.Values) >= 1 {
			chnl = data.Values[0]
		}
		err := bot.ModifyGuildConfig(event.GuildID, "honeypot.channel", chnl)
		if err != nil {
			log.Printf("Error modifying guild config: %s\n", err)
			return
		}
		cfg.SendRefreshInteraction(bot, event.Interaction)
	}
	if data.CustomID == "configurator-content-role-bypass-select" {
		allowedRoles := strings.Join(data.Values, ",")
		err := bot.ModifyGuildConfig(event.GuildID, "honeypot.allowed_roles", allowedRoles)
		if err != nil {
			log.Printf("Error modifying guild config: %s\n", err)
			return
		}
		cfg.SendRefreshInteraction(bot, event.Interaction)
	}
	if data.CustomID == "configurator-content-action-select" {
		action := strings.Join(data.Values, ",")
		err := bot.ModifyGuildConfig(event.GuildID, "honeypot.action", action)
		if err != nil {
			log.Printf("Error modifying guild config: %s\n", err)
			return
		}
		cfg.SendRefreshInteraction(bot, event.Interaction)
	}
	if data.CustomID == "configurator-content-edit-purge" {
		deleteMessageDays, err := bot.QueryGuildConfig(cfg.msg.GuildID, "honeypot.delete_message_days")
		if err != nil {
			log.Printf("Error querying guild config: %s\n", err)
			deleteMessageDays = ""
		}
		deleteMessageDays = strings.TrimSpace(deleteMessageDays)

		err = bot.SimpleInputModal(event.Interaction, "Edit value", "Edit config value", "", deleteMessageDays,
			func(i *discordgo.InteractionCreate, s string) {
				if n, err := strconv.ParseInt(s, 10, 64); err != nil || n < 0 || n > 7 {
					bot.EphemeralResponseLog(i.Interaction, "Value must be a number between 0 and 7.")
					return
				}

				err := bot.ModifyGuildConfig(event.GuildID, "honeypot.delete_message_days", s)
				if err != nil {
					log.Printf("Error modifying guild config: %s\n", err)
					return
				}
				err = cfg.SendRefreshInteraction(bot, i.Interaction)
				if err != nil {
					log.Printf("Error responding: %s\n", err)
				}
			})
		if err != nil {
			log.Printf("Error responding with modal: %s\n", err)
		}
	}
	if data.CustomID == "configurator-content-edit-message" {
		deleteMessageDays, err := bot.QueryGuildConfig(cfg.msg.GuildID, "honeypot.message")
		if err != nil {
			log.Printf("Error querying guild config: %s\n", err)
			deleteMessageDays = ""
		}
		deleteMessageDays = strings.TrimSpace(deleteMessageDays)

		err = bot.SimpleInputModal(event.Interaction, "Edit value", "Edit config value", "", deleteMessageDays,
			func(i *discordgo.InteractionCreate, s string) {
				err := bot.ModifyGuildConfig(event.GuildID, "honeypot.message", s)
				if err != nil {
					log.Printf("Error modifying guild config: %s\n", err)
					return
				}
				err = cfg.SendRefreshInteraction(bot, i.Interaction)
				if err != nil {
					log.Printf("Error responding: %s\n", err)
				}
			})
		if err != nil {
			log.Printf("Error responding with modal: %s\n", err)
		}
	}
}

// Logging tab
type ConfigTabLogging struct{ ConfigTab }

func (h ConfigTabLogging) Data() ConfigTabData {
	return ConfigTabData{
		ID:    "logging",
		Label: "Logging",
		Emoji: "📝",
	}
}

func (h ConfigTabLogging) ModifyEmbed(embed *discordgo.MessageEmbed, bot *Bot, cfg *ConfigView) {
	// Logging channel
	loggingChannel, err := bot.QueryGuildConfig(cfg.msg.GuildID, "logging.log")
	if err != nil {
		log.Printf("Error querying guild config: %s\n", err)
		loggingChannel = "error"
	}

	embed.Fields = append(embed.Fields, &discordgo.MessageEmbedField{
		Name: "Logging channel",
		Value: "-# Where you want logs to be displayed\n" +
			"`mb!config set logging.log -channel <channel>`\n\n" +
			"Example value: `#log / 1581447922044641340`\n" +
			"Current value: `" + loggingChannel + "`",
	})

	// Modlog channel
	modlogChannel, err := bot.QueryGuildConfig(cfg.msg.GuildID, "moderator.log")
	if err != nil {
		log.Printf("Error querying guild config: %s\n", err)
		modlogChannel = "error"
	}

	embed.Fields = append(embed.Fields, &discordgo.MessageEmbedField{
		Name: "Moderation log channel",
		Value: "-# Where you want recorded infractions to be logged\n" +
			"`mb!config set moderator.log -channel <channel>`\n\n" +
			"Example value: `#moderator-log / 1581123723589714160`\n" +
			"Current value: `" + modlogChannel + "`",
	})
}

func (h ConfigTabLogging) Body(bot *Bot, cfg *ConfigView) []discordgo.MessageComponent {
	zero := 0

	// Main log channel
	logChannelID, err := bot.QueryGuildConfig(cfg.msg.GuildID, "logging.log")
	if err != nil {
		log.Printf("Error querying guild config: %s\n", err)
		logChannelID = ""
	}
	logChannelID = strings.TrimSpace(logChannelID)

	logChannelSelect := discordgo.SelectMenu{
		MenuType:     discordgo.ChannelSelectMenu,
		CustomID:     "configurator-content-log-select",
		MinValues:    &zero,
		ChannelTypes: []discordgo.ChannelType{discordgo.ChannelTypeGuildText},
	}

	if IsSnowflake(logChannelID) {
		logChannelSelect.DefaultValues = append(logChannelSelect.DefaultValues, discordgo.SelectMenuDefaultValue{
			ID:   logChannelID,
			Type: discordgo.SelectMenuDefaultValueChannel,
		})
	}

	// Moderation log channel
	modlogChannelID, err := bot.QueryGuildConfig(cfg.msg.GuildID, "moderator.log")
	if err != nil {
		log.Printf("Error querying guild config: %s\n", err)
		modlogChannelID = ""
	}
	modlogChannelID = strings.TrimSpace(modlogChannelID)

	modlogChannelSelect := discordgo.SelectMenu{
		MenuType:     discordgo.ChannelSelectMenu,
		CustomID:     "configurator-content-modlog-select",
		MinValues:    &zero,
		ChannelTypes: []discordgo.ChannelType{discordgo.ChannelTypeGuildText},
	}

	if IsSnowflake(modlogChannelID) {
		modlogChannelSelect.DefaultValues = append(modlogChannelSelect.DefaultValues, discordgo.SelectMenuDefaultValue{
			ID:   modlogChannelID,
			Type: discordgo.SelectMenuDefaultValueChannel,
		})
	}

	return []discordgo.MessageComponent{
		discordgo.TextDisplay{
			Content: "Logging channel\n-# Where you want logs to be displayed",
		},
		discordgo.ActionsRow{
			Components: []discordgo.MessageComponent{
				logChannelSelect,
			},
		},
		discordgo.TextDisplay{
			Content: "Moderation log channel\n-# Where you want recorded infractions to be logged",
		},
		discordgo.ActionsRow{
			Components: []discordgo.MessageComponent{
				modlogChannelSelect,
			},
		},
	}
}
func (h ConfigTabLogging) OnComponent(bot *Bot, cfg *ConfigView, event *discordgo.InteractionCreate, data *discordgo.MessageComponentInteractionData) {
	if data.CustomID == "configurator-content-log-select" {
		chnl := strings.Join(data.Values, ",")
		err := bot.ModifyGuildConfig(event.GuildID, "logging.log", chnl)
		if err != nil {
			log.Printf("Error modifying guild config: %s\n", err)
			return
		}
		cfg.SendRefreshInteraction(bot, event.Interaction)
	}
	if data.CustomID == "configurator-content-modlog-select" {
		chnl := strings.Join(data.Values, ",")
		err := bot.ModifyGuildConfig(event.GuildID, "moderator.log", chnl)
		if err != nil {
			log.Printf("Error modifying guild config: %s\n", err)
			return
		}
		cfg.SendRefreshInteraction(bot, event.Interaction)
	}
}
