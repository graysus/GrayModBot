package main

import (
	"fmt"
	"log"
	"math/rand"
	"strings"
	"sync"
	"time"

	"github.com/graysus/discordgo"
)

type ActiveUnbanModal struct {
	uid, gid      string
	chanid, msgid string
	caseid        string
	time          time.Time
}

type ActiveUnbanModals struct {
	sync.RWMutex
	modals map[string]ActiveUnbanModal
}

var activeUnbanModals ActiveUnbanModals

func InitUnbanModals(bot *Bot) {
	activeUnbanModals = ActiveUnbanModals{
		modals: map[string]ActiveUnbanModal{},
	}

	go func() {
		for {
			time.Sleep(time.Second * 60)

			activeUnbanModals.Lock()
			expiryTime := time.Now().Add(time.Minute * -20)
			purgeKeys := []string{}
			for k, v := range activeUnbanModals.modals {
				if v.time.Before(expiryTime) {
					purgeKeys = append(purgeKeys, k)
				}
			}
			for _, k := range purgeKeys {
				delete(activeUnbanModals.modals, k)
			}
			activeUnbanModals.Unlock()
		}
	}()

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

				// Save modal data in map
				activeUnbanModals.Lock()
				defer activeUnbanModals.Unlock()

				var n uint64
				ok := true

				for ok {
					n = rand.Uint64()
					_, ok = activeUnbanModals.modals[fmt.Sprintf("unban_modal_%d", n)]
				}

				mod := ActiveUnbanModal{
					uid:    infr.UID,
					gid:    infr.GID,
					chanid: i.ChannelID,
					msgid:  i.Message.ID,
					caseid: infr.CaseID,
					time:   time.Now(),
				}

				activeUnbanModals.modals[fmt.Sprintf("unban_modal_%d", n)] = mod

				// create modal
				falsevalue := false
				err = bot.Sess.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
					Type: discordgo.InteractionResponseModal,
					Data: &discordgo.InteractionResponseData{
						CustomID: fmt.Sprintf("unban_modal_%d", n),
						Title:    "Unban " + userdata.Username + " (" + infr.UID + ")",
						Components: []discordgo.MessageComponent{
							discordgo.Label{
								Label:       "Reason for unban:",
								Description: "",
								Component: discordgo.TextInput{
									CustomID:  "unban_reason",
									Style:     discordgo.TextInputShort,
									Required:  &falsevalue,
									MaxLength: 250,
								},
							},
						},
					},
				})
				if err != nil {
					log.Printf("Error sending response: %s\n", err)
					return
				}
			}
		}
		if i.Type == discordgo.InteractionModalSubmit {
			data := i.ModalSubmitData()
			if !strings.HasPrefix(data.CustomID, "unban_modal_") {
				return
			}

			lbl, ok := data.Components[0].(*discordgo.Label)
			if !ok {
				return
			}
			txt, ok := lbl.Component.(*discordgo.TextInput)
			if !ok {
				return
			}
			reason := txt.Value

			activeUnbanModals.Lock()
			defer activeUnbanModals.Unlock()

			modal, ok := activeUnbanModals.modals[data.CustomID]
			if !ok {
				err := bot.Sess.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
					Type: discordgo.InteractionResponseChannelMessageWithSource,
					Data: &discordgo.InteractionResponseData{
						Content: "The interaction has expired after 20 minutes of inactivity, please try again.\n" + reason,
						Flags:   discordgo.MessageFlagsEphemeral,
					},
				})
				if err != nil {
					fmt.Printf("Error sending failure response: %s\n", err)
				}
				return
			}
			caseid, err := bot.CreateUnban(&Infraction{
				UID: modal.uid,
				GID: modal.gid,

				Reason:       reason,
				ChannelID:    modal.chanid,
				ModeratorUID: i.Member.User.ID,
			}, false)

			if err != nil {
				fmt.Printf("Error unbanning member due to button: %s\n", err)
				return
			}

			err = bot.Sess.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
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
				Channel:    modal.chanid,
				ID:         modal.msgid,
			})
			if err != nil {
				fmt.Printf("Error disabling unban button: %s\n", err)
			}
		}
	})
}
