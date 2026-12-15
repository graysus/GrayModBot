package main

import (
	"fmt"
	"log"

	"github.com/graysus/discordgo"
)

func InitUnbanModals(bot *Bot) {
	bot.Sess.AddHandler(func(s *discordgo.Session, i *discordgo.InteractionCreate) {
		if i.Type == discordgo.InteractionMessageComponent {
			switch i.MessageComponentData().CustomID {
			case "unban":
				// Step 1. Get case ID from message
				caseid, err := bot.CaseIDOfLogMessage(i.GuildID, i.ChannelID, i.Message.ID)

				if err != nil {
					log.Printf("Error querying unban button data: %s\n", err)
					return
				}

				if caseid == "" {
					// Bug?
					err := bot.Sess.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
						Type: discordgo.InteractionResponseUpdateMessage,
						Data: &discordgo.InteractionResponseData{
							Components: *bot.CreateUnbanButton(true),
						},
					})
					if err != nil {
						log.Printf("Error editing log message: %s\n", err)
						return
					}
					return
				}

				// Step 2. Get infraction from case ID
				infr, err := bot.GetInfractionByCaseID(i.GuildID, caseid)
				if err != nil {
					log.Printf("Error querying infraction: %s\n", err)
					return
				}

				userdata, err := bot.Sess.User(infr.UID)
				if err != nil {
					log.Printf("Error querying user data: %s\n", err)
					return
				}

				err = bot.SimpleInputModal(i.Interaction,
					"Unban "+userdata.Username+" ("+infr.UID+")",
					"Reason for unban:", "", "",
					func(i2 *discordgo.InteractionCreate, reason string) {
						caseid, err := bot.CreateUnban(&Infraction{
							UID: infr.UID,
							GID: infr.GID,

							Reason:       reason,
							ChannelID:    i.ChannelID,
							ModeratorUID: i2.Member.User.ID,
						}, false)

						if err != nil {
							fmt.Printf("Error unbanning member due to button: %s\n", err)
							return
						}

						err = bot.Sess.InteractionRespond(i2.Interaction, &discordgo.InteractionResponse{
							Type: discordgo.InteractionResponseChannelMessageWithSource,
							Data: &discordgo.InteractionResponseData{
								Content: "Unbanned user with reason (Case ID `" + caseid + "`): " + reason,
								Flags:   discordgo.MessageFlagsEphemeral,
							},
						})
						if err != nil {
							fmt.Printf("Error sending success response: %s\n", err)
						}
						_, err = bot.Sess.ChannelMessageEditComplex(&discordgo.MessageEdit{
							Components: bot.CreateUnbanButton(true),
							Channel:    i.ChannelID,
							ID:         i.Message.ID,
						})
						if err != nil {
							fmt.Printf("Error disabling unban button: %s\n", err)
						}
					})
				if err != nil {
					log.Printf("Error sending response: %s\n", err)
					return
				}
			}
		}
	})
}
