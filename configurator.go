package main

import (
	"fmt"
	"log"
	"strings"

	"github.com/graysus/discordgo"
)

type ConfigView struct {
	msg *discordgo.Message
	tab string

	NoComponents bool
}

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
	container := discordgo.Container{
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
			container.Components = append(container.Components, i.Body(bot, cfg)...)
		}
	}
	return []discordgo.MessageComponent{container}
}

func (cfg *ConfigView) GenerateViewEmbed(bot *Bot) *discordgo.MessageEmbed {
	embed := &discordgo.MessageEmbed{
		Color:       0x5080FF,
		Title:       "Configuration",
		Description: "Use the reactions to select a tab!\n",
	}

	shownTabs := []string{}
	for _, i := range tabs {
		if i.Data().ID == cfg.tab {
			shownTabs = append(shownTabs, fmt.Sprintf("%s **%s**", i.Data().Emoji, i.Data().Label))
		} else {
			shownTabs = append(shownTabs, fmt.Sprintf("%s %s", i.Data().Emoji, i.Data().Label))
		}
	}
	embed.Description += strings.Join(shownTabs, " - ")

	for _, i := range tabs {
		if i.Data().ID == cfg.tab {
			i.ModifyEmbed(embed, bot, cfg)
		}
	}
	return embed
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
		if m.GuildID == "" {
			bot.ReplyLog(m, "This command must be used in a server.")
			return nil
		}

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
			tab: tabs[0].Data().ID,
			msg: m,

			NoComponents: param == "nocomponents",
		}

		if bot.Sess.Mode == discordgo.ModeFluxer {
			cfgView.NoComponents = true
		}

		var response *discordgo.Message

		if !cfgView.NoComponents {
			components := cfgView.GenerateView(bot)
			response, err = bot.Sess.ChannelMessageSendComplex(m.ChannelID, &discordgo.MessageSend{
				Components: components,
				Flags:      discordgo.MessageFlagsIsComponentsV2,
			})
			if err != nil {
				return err
			}
		} else {
			embeds := cfgView.GenerateViewEmbed(bot)
			response, err = bot.Sess.ChannelMessageSendComplex(m.ChannelID, &discordgo.MessageSend{
				Embeds: []*discordgo.MessageEmbed{embeds},
			})
			if err != nil {
				return err
			}

			// react with all emojis
			for _, i := range tabs {
				err := bot.Sess.MessageReactionAdd(response.ChannelID, response.ID, i.Data().Emoji)
				if err != nil {
					return err
				}
			}
		}

		(*bot.configMap)[response.ID] = cfgView

		return nil
	}
}

func InitConfigurator(bot *Bot) {
	bot.configMap = &map[string]*ConfigView{}

	bot.Sess.AddHandler(func(_ *discordgo.Session, event *discordgo.MessageReactionAdd) {
		if event.UserID == bot.Sess.State.User.ID {
			return
		}

		view, ok := (*bot.configMap)[event.MessageID]
		if !ok {
			// no view
			return
		}

		selTabID := ""

		for _, i := range tabs {
			if strings.TrimSpace(i.Data().Emoji) == strings.TrimSpace(event.Emoji.Name) {
				selTabID = i.Data().ID
			}
		}

		if selTabID == "" {
			return
		}

		// remove the reaction
		err := bot.Sess.MessageReactionRemove(event.ChannelID, event.MessageID, event.Emoji.Name, event.UserID)
		if err != nil {
			fmt.Printf("Error removing reaction: %s\n", err)
			return
		}

		if event.UserID != view.msg.Author.ID {
			// ignore other people
			return
		}

		view.tab = selTabID

		// get our message
		msg, err := bot.Sess.State.Message(event.ChannelID, event.MessageID)
		if err == discordgo.ErrStateNotFound {
			msg, err = bot.Sess.ChannelMessage(event.ChannelID, event.MessageID)
		}
		if err != nil {
			fmt.Printf("Error getting message: %s\n", err)
			return
		}

		bot.Sess.ChannelMessageEditEmbed(msg.ChannelID, msg.ID, view.GenerateViewEmbed(bot))
	})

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
