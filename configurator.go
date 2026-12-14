package main

import (
	"log"
	"slices"
	"strings"

	"github.com/graysus/discordgo"
)

type ConfigView struct {
	msg *discordgo.Message
	tab string
}

type ConfigTabData struct {
	ID, Label, Emoji string
}

type ConfigTab interface {
	Data() ConfigTabData
	Body(bot *Bot, cfg *ConfigView) []discordgo.MessageComponent
	OnComponent(bot *Bot, cfg *ConfigView, event *discordgo.InteractionCreate, data *discordgo.MessageComponentInteractionData)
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

func (h ConfigTabHoneypot) Body(bot *Bot, cfg *ConfigView) []discordgo.MessageComponent {
	// Honeypot select
	zero := 0
	honeypotSelect := discordgo.SelectMenu{
		CustomID:  "configurator-content-honeypot-select",
		MinValues: &zero,
	}

	honeypotChannelID, err := bot.QueryGuildConfig(cfg.msg.GuildID, "honeypot.channel")
	if err != nil {
		log.Printf("Error querying guild config: %s\n", err)
		honeypotChannelID = ""
	}
	honeypotChannelID = strings.TrimSpace(honeypotChannelID)

	channels, err := bot.Sess.GuildChannels(cfg.msg.GuildID)
	if err != nil {
		log.Printf("Error: %s\n", err)
		return []discordgo.MessageComponent{}
	}

	slices.SortFunc(channels, func(a, b *discordgo.Channel) int {
		return a.Position - b.Position
	})

	canShowAllChannels := true

	for _, channel := range channels {
		if len(honeypotSelect.Options) >= 25 {
			canShowAllChannels = false
			break
		}
		if channel.Type != discordgo.ChannelTypeGuildText {
			continue
		}
		// make sure @everyone has send message perms in this channel
		// TODO: check that @everyone has send message perms globally
		everyoneHasSendMessages := true
		for _, over := range channel.PermissionOverwrites {
			if over.Type == discordgo.PermissionOverwriteTypeRole && over.ID == channel.GuildID {
				if over.Deny&discordgo.PermissionSendMessages != 0 || over.Deny&discordgo.PermissionViewChannel != 0 {
					everyoneHasSendMessages = false
				}
				if over.Allow&discordgo.PermissionSendMessages != 0 && over.Allow&discordgo.PermissionViewChannel != 0 {
					everyoneHasSendMessages = true
				}
			}
		}

		if !everyoneHasSendMessages {
			continue
		}

		option := discordgo.SelectMenuOption{
			Label:   "#" + channel.Name,
			Value:   channel.ID,
			Default: honeypotChannelID == channel.ID,
		}
		honeypotSelect.Options = append(honeypotSelect.Options, option)
	}

	// Bypass roles select
	roleBypassSelect := discordgo.SelectMenu{
		CustomID:  "configurator-content-role-bypass-select",
		MinValues: &zero,
		MaxValues: 25,
	}

	roleBypassIDList, err := bot.QueryGuildConfig(cfg.msg.GuildID, "honeypot.allowed_roles")
	if err != nil {
		log.Printf("Error querying guild config: %s\n", err)
		roleBypassIDList = ""
	}
	roleBypassIDList = strings.TrimSpace(roleBypassIDList)

	roles, err := bot.Sess.GuildRoles(cfg.msg.GuildID)
	if err != nil {
		log.Printf("Error: %s\n", err)
		return []discordgo.MessageComponent{}
	}

	slices.SortFunc(roles, func(a, b *discordgo.Role) int {
		return b.Position - a.Position
	})

	canShowAllRoles := true

	for n, role := range roles {
		if n >= 25 {
			canShowAllRoles = false
			break
		}
		// do not include @everyone role
		if role.ID == cfg.msg.GuildID {
			continue
		}

		option := discordgo.SelectMenuOption{
			Label:   "@" + role.Name,
			Value:   role.ID,
			Default: MatchesList([]string{role.ID}, roleBypassIDList),
		}
		roleBypassSelect.Options = append(roleBypassSelect.Options, option)
	}

	if len(roleBypassSelect.Options) < roleBypassSelect.MaxValues {
		roleBypassSelect.MaxValues = len(roleBypassSelect.Options)
	}

	shownChannelsWarning := ""
	if !canShowAllChannels {
		shownChannelsWarning = "\n⚠️ Not all channels can be shown here."
	}

	shownRolesWarning := ""
	if !canShowAllRoles {
		shownRolesWarning = "\n⚠️ Not all roles can be shown here."
	}

	return []discordgo.MessageComponent{
		discordgo.TextDisplay{
			Content: "Honeypot channel\n-# Choose the channel for the honeypot." + shownChannelsWarning,
		},
		discordgo.ActionsRow{
			Components: []discordgo.MessageComponent{
				honeypotSelect,
			},
		},
		discordgo.TextDisplay{
			Content: "Bypass roles\n-# Choose the roles that can bypass the honeypot." + shownRolesWarning,
		},
		discordgo.ActionsRow{
			Components: []discordgo.MessageComponent{
				roleBypassSelect,
			},
		},
	}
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
func (h ConfigTabLogging) Body(bot *Bot, cfg *ConfigView) []discordgo.MessageComponent {
	zero := 0
	channelSelect := discordgo.SelectMenu{
		CustomID:  "configurator-content-log-select",
		MinValues: &zero,
	}

	logChannelID, err := bot.QueryGuildConfig(cfg.msg.GuildID, "logging.log")
	if err != nil {
		log.Printf("Error querying guild config: %s\n", err)
		logChannelID = ""
	}
	logChannelID = strings.TrimSpace(logChannelID)

	channels, err := bot.Sess.GuildChannels(cfg.msg.GuildID)
	if err != nil {
		log.Printf("Error: %s\n", err)
		return []discordgo.MessageComponent{}
	}

	for _, channel := range channels {
		if channel.Type != discordgo.ChannelTypeGuildText {
			continue
		}

		option := discordgo.SelectMenuOption{
			Label:   "#" + channel.Name,
			Value:   channel.ID,
			Default: logChannelID == channel.ID,
		}
		channelSelect.Options = append(channelSelect.Options, option)
	}

	return []discordgo.MessageComponent{
		discordgo.TextDisplay{
			Content: "Logging channel\n-# Where you want logs to be displayed",
		},
		discordgo.ActionsRow{
			Components: []discordgo.MessageComponent{
				channelSelect,
			},
		},
	}
}
func (h ConfigTabLogging) OnComponent(bot *Bot, cfg *ConfigView, event *discordgo.InteractionCreate, data *discordgo.MessageComponentInteractionData) {
	if data.CustomID == "configurator-content-log-select" {
		chnl := ""
		if len(data.Values) >= 1 {
			chnl = data.Values[0]
		}
		err := bot.ModifyGuildConfig(event.GuildID, "logging.log", chnl)
		if err != nil {
			log.Printf("Error modifying guild config: %s\n", err)
			return
		}
		cfg.SendRefreshInteraction(bot, event.Interaction)
	}
}

var tabs = []ConfigTab{ConfigTabHoneypot{}, ConfigTabLogging{}}

func (cfg *ConfigView) TopBar() discordgo.MessageComponent {
	buttons := []discordgo.MessageComponent{}
	for _, tab := range tabs {
		button := discordgo.Button{}

		selected := false
		if tab.Data().ID == cfg.tab {
			selected = true
		}

		if selected {
			button.Style = discordgo.PrimaryButton
		} else {
			button.Style = discordgo.SecondaryButton
		}
		button.Label = tab.Data().Label
		button.Emoji = &discordgo.ComponentEmoji{Name: tab.Data().Emoji}
		button.CustomID = "configurator-topbar-" + tab.Data().ID

		buttons = append(buttons, button)
	}

	return discordgo.ActionsRow{
		Components: buttons,
	}
}

func (cfg *ConfigView) GenerateView(bot *Bot) []discordgo.MessageComponent {
	color := 0x5080FF
	embed := discordgo.Container{
		AccentColor: &color,
		Components: []discordgo.MessageComponent{
			discordgo.TextDisplay{
				Content: "### Configuration",
			},
			cfg.TopBar(),
			discordgo.Separator{},
		},
	}
	for _, i := range tabs {
		if i.Data().ID == cfg.tab {
			embed.Components = append(embed.Components, i.Body(bot, cfg)...)
		}
	}
	return []discordgo.MessageComponent{embed}
}

func (cfg *ConfigView) SendRefreshInteraction(bot *Bot, inter *discordgo.Interaction) error {
	return bot.Sess.InteractionRespond(inter, &discordgo.InteractionResponse{
		Type: discordgo.InteractionResponseUpdateMessage,
		Data: &discordgo.InteractionResponseData{
			Components: cfg.GenerateView(bot),
			Flags:      discordgo.MessageFlagsIsComponentsV2,
		},
	})
}

func AddConfigurator() {
	commands["configurator"] = func(bot *Bot, m *discordgo.Message, param string) error {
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

		cfgView := &ConfigView{
			tab: "honeypot",
			msg: m,
		}

		components := cfgView.GenerateView(bot)
		response, err := bot.Sess.ChannelMessageSendComplex(m.ChannelID, &discordgo.MessageSend{
			Components: components,
			Flags:      discordgo.MessageFlagsIsComponentsV2,
		})

		if err != nil {
			return err
		}

		(*bot.configMap)[response.ID] = cfgView

		return nil
	}
}

func InitConfigurator(bot *Bot) {
	bot.configMap = &map[string]*ConfigView{}

	bot.Sess.AddHandler(func(_ *discordgo.Session, event *discordgo.InteractionCreate) {
		if event.Type != discordgo.InteractionMessageComponent {
			return
		}
		d := event.MessageComponentData()

		if strings.HasPrefix(d.CustomID, "configurator-topbar-") {
			if event.Message == nil {
				log.Println("got invalid interaction: `configurator-topbar-` specified but message is nil")
				return
			}

			// set tab
			view, ok := (*bot.configMap)[event.Message.ID]
			if !ok {
				log.Println("got invalid interaction: `configurator-topbar-` specified but no attached view")
				return
			}

			if event.Member.User.ID != view.msg.Author.ID {
				bot.Sess.InteractionRespond(event.Interaction, &discordgo.InteractionResponse{
					Type: discordgo.InteractionResponseChannelMessageWithSource,
					Data: &discordgo.InteractionResponseData{
						Content: "You cannot interact with this view.",
						Flags:   discordgo.MessageFlagsEphemeral,
					},
				})
				return
			}

			// set the tab in question to active
			view.tab, _ = strings.CutPrefix(d.CustomID, "configurator-topbar-")

			// we wanna edit the view to reflect
			err := view.SendRefreshInteraction(bot, event.Interaction)

			if err != nil {
				log.Printf("Error sending new view: %s\n", err)
			}
		} else if strings.HasPrefix(d.CustomID, "configurator-content-") {
			if event.Message == nil {
				log.Println("got invalid interaction: `configurator-topbar-` specified but message is nil")
				return
			}

			// get view
			view, ok := (*bot.configMap)[event.Message.ID]
			if !ok {
				log.Println("got invalid interaction: `configurator-topbar-` specified but no attached view")
				return
			}

			if event.Member.User.ID != view.msg.Author.ID {
				bot.Sess.InteractionRespond(event.Interaction, &discordgo.InteractionResponse{
					Type: discordgo.InteractionResponseChannelMessageWithSource,
					Data: &discordgo.InteractionResponseData{
						Content: "You cannot interact with this view.",
						Flags:   discordgo.MessageFlagsEphemeral,
					},
				})
				return
			}

			for _, tab := range tabs {
				if view.tab == tab.Data().ID {
					tab.OnComponent(bot, view, event, &d)
				}
			}
		}
	})
}
