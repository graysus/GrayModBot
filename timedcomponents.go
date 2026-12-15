package main

import (
	"fmt"
	"math/rand"
	"strings"
	"sync"
	"time"

	"github.com/graysus/discordgo"
)

type ActiveTimedComponent struct {
	callback func(bot *Bot, inter *discordgo.InteractionCreate, data *discordgo.ModalSubmitInteractionData)
	time     time.Time
}

type TimedComponentsManager struct {
	sync.RWMutex
	components map[string]ActiveTimedComponent
}

var timedComponentsMgr TimedComponentsManager

func CreateModalID(callback func(bot *Bot, inter *discordgo.InteractionCreate, data *discordgo.ModalSubmitInteractionData)) string {
	// Save modal data in map
	timedComponentsMgr.Lock()
	defer timedComponentsMgr.Unlock()

	var n uint64
	var modid string
	ok := true

	for ok {
		n = rand.Uint64()
		modid = fmt.Sprintf("timed_modal_%d", n)
		_, ok = timedComponentsMgr.components[modid]
	}

	mod := ActiveTimedComponent{
		callback: callback,
		time:     time.Now(),
	}

	timedComponentsMgr.components[modid] = mod

	return modid
}

func TimedComponentsStartup() {
	timedComponentsMgr = TimedComponentsManager{
		components: map[string]ActiveTimedComponent{},
	}

	go func() {
		for {
			time.Sleep(time.Second * 60)

			timedComponentsMgr.Lock()
			expiryTime := time.Now().Add(time.Minute * -20)
			purgeKeys := []string{}
			for k, v := range timedComponentsMgr.components {
				if v.time.Before(expiryTime) {
					purgeKeys = append(purgeKeys, k)
				}
			}
			for _, k := range purgeKeys {
				delete(timedComponentsMgr.components, k)
			}
			timedComponentsMgr.Unlock()
		}
	}()
}

func InitTimedComponents(bot *Bot) {
	bot.Sess.AddHandler(func(s *discordgo.Session, i *discordgo.InteractionCreate) {
		if i.Type == discordgo.InteractionModalSubmit {
			data := i.ModalSubmitData()
			if !strings.HasPrefix(data.CustomID, "timed_modal_") {
				return
			}

			timedComponentsMgr.Lock()
			defer timedComponentsMgr.Unlock()

			modal, ok := timedComponentsMgr.components[data.CustomID]
			if !ok {
				err := bot.Sess.InteractionRespond(i.Interaction, &discordgo.InteractionResponse{
					Type: discordgo.InteractionResponseChannelMessageWithSource,
					Data: &discordgo.InteractionResponseData{
						Content: "The interaction has expired after 20 minutes of inactivity, please try again.",
						Flags:   discordgo.MessageFlagsEphemeral,
					},
				})
				if err != nil {
					fmt.Printf("Error sending failure response: %s\n", err)
				}
				return
			}
			modal.callback(bot, i, &data)
		}
	})
}
