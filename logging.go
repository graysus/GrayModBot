package main

import (
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/graysus/discordgo"
)

type EditRange struct {
	StartOld, LengthOld int
	StartNew, LengthNew int
}

func GetEditRanges(oldS string, newS string) []EditRange {
	edits := []EditRange{}

	// simple version because this is kinda hard to pull off
	start1, end1 := 0, len(oldS)
	start2, end2 := 0, len(newS)

	for start1 < len(oldS) && start2 < len(newS) && oldS[start1] == newS[start2] {
		start1++
		start2++
	}
	for end1 > start1 && end2 > start2 && oldS[end1-1] == newS[end2-1] {
		end1--
		end2--
	}

	edits = append(edits, EditRange{
		StartOld:  start1,
		StartNew:  start2,
		LengthOld: end1 - start1,
		LengthNew: end2 - start2,
	})

	return edits
}

func GetEditDifference(oldS string, newS string) []string {
	items := []string{}

	// render difference
	ranges := GetEditRanges(oldS, newS)

	for _, r := range ranges {
		if r.LengthOld == 0 && r.LengthNew == 0 {
			continue
		} else if r.LengthOld == 0 {
			items = append(items, "inserted -> __"+newS[r.StartNew:r.StartNew+r.LengthNew]+"__")
		} else if r.LengthNew == 0 {
			items = append(items, "__"+oldS[r.StartOld:r.StartOld+r.LengthOld]+"__ -> deleted")
		} else {
			items = append(items, "__"+oldS[r.StartOld:r.StartOld+r.LengthOld]+"__ -> __"+newS[r.StartNew:r.StartNew+r.LengthNew]+"__")
		}
	}

	return items
}

func (bot *Bot) CreateMessageEventTemplate(title string, color int, author *discordgo.User, message *discordgo.Message, deleted bool) discordgo.MessageEmbed {
	embed := discordgo.MessageEmbed{
		Title: title,
		Color: color,

		Description: fmt.Sprintf("Channel: <#%s> (`%s`)", message.ChannelID, message.ChannelID),

		Fields: []*discordgo.MessageEmbedField{},
	}

	if author != nil {
		embed.Author = &discordgo.MessageEmbedAuthor{
			IconURL: bot.Sess.Endpoints.UserAvatar(author.ID, author.Avatar),
			Name:    bot.GetUsername(author),
		}
		embed.Description += fmt.Sprintf("\nAuthor: <@%s> (`%s`)", author.ID, author.ID)
	}

	if deleted {
		embed.Description += fmt.Sprintf("\nMessage ID: `%s`\nSent: <t:%d:s>", message.ID, message.Timestamp.Unix())
	} else {
		embed.Description += "\n[Jump to message](" + bot.GetMessageLink(message) + ")"
	}

	return embed
}

func (bot *Bot) SendEmbedInLogChannel(gid string, embed *discordgo.MessageEmbed) {
	logChannelID, err := bot.QueryGuildConfig(gid, "logging.log")

	if err != nil {
		log.Printf("Error looking up log channel: %s\n", err)
		return
	}

	if strings.TrimSpace(logChannelID) == "" {
		return
	}

	logChannel, err := bot.Sess.State.Channel(logChannelID)

	// TODO: notify mods if channel is invalid
	if err != nil {
		log.Printf("Error looking up log channel: %s\n", err)
		return
	}

	// TODO: notify mods if channel is on a different guild
	if logChannel == nil || logChannel.GuildID != gid {
		return
	}

	// TODO: notify mods if no permission to send in channel
	_, err = bot.Sess.ChannelMessageSendEmbed(strings.TrimSpace(logChannelID), embed)
	if err != nil {
		log.Printf("Error sending message in log channel: %s\n", err)
		return
	}
}

func (bot *Bot) AddInMessageDatabase(message *discordgo.Message) error {
	// permanent store
	res, err := bot.DB.Query(
		"replace into message_database (gid, channel_id, message_id, uid, time, content) values (:1, :2, :3, :4, :5, :6)",
		message.GuildID, message.ChannelID, message.ID,
		message.Author.ID, message.Timestamp.UnixMilli(), message.Content)
	if err != nil {
		return err
	}

	defer res.Close()
	return nil
}

func (bot *Bot) DelFromMessageDatabase(message_id string) error {
	res, err := bot.DB.Query("delete from message_database where message_id = :1", message_id)
	if err != nil {
		return err
	}

	defer res.Close()
	return nil
}

func (bot *Bot) GetFromMessageDatabase(message_id string) (*discordgo.Message, error) {
	res, err := bot.DB.Query("select gid, channel_id, message_id, uid, time, content from message_database where message_id = :1", message_id)
	if err != nil {
		log.Printf("Error removing from message database: %s\n", err)
	}

	defer res.Close()

	if !res.Next() {
		return nil, nil
	}
	if err := res.Err(); err != nil {
		return nil, err
	}

	msg := &discordgo.Message{}

	var authorID string
	var timestamp int64

	if err := res.Scan(&msg.GuildID, &msg.ChannelID, &msg.ID, &authorID, &timestamp, &msg.Content); err != nil {
		return nil, err
	}

	msg.Timestamp = time.UnixMilli(timestamp)

	author, err := bot.Sess.User(authorID)
	if err != nil {
		return nil, err
	}

	msg.Author = author

	return msg, nil
}

func InitLogging(bot *Bot) {
	bot.Sess.AddHandler(func(_ *discordgo.Session, event *discordgo.MessageCreate) {
		if event.Author.Bot {
			return
		}

		if err := bot.AddInMessageDatabase(event.Message); err != nil {
			fmt.Printf("Error storing in message database: %s\n", err)
			return
		}
	})
	bot.Sess.AddHandler(func(_ *discordgo.Session, event *discordgo.MessageUpdate) {
		if event.Author.Bot {
			return
		}

		if event.BeforeUpdate == nil {
			// get message from database (if exists)
			msg, err := bot.GetFromMessageDatabase(event.Message.ID)
			if err != nil {
				fmt.Printf("Error getting message from database: %s\n", err)
			} else {
				event.BeforeUpdate = msg
			}
		}

		defer func() {
			// update message in database
			if err := bot.AddInMessageDatabase(event.Message); err != nil {
				fmt.Printf("Error updating message database: %s\n", err)
				return
			}
		}()

		embed := bot.CreateMessageEventTemplate("Message Edit", 0xFFFF50, event.Author, event.Message, false)
		if event.BeforeUpdate != nil {
			if event.Content != event.BeforeUpdate.Content {
				embed.Fields = append(embed.Fields, &discordgo.MessageEmbedField{
					Name:  "Old Content",
					Value: event.BeforeUpdate.Content,
				}, &discordgo.MessageEmbedField{
					Name:  "New Content",
					Value: event.Content,
				}, &discordgo.MessageEmbedField{
					Name:  "Difference",
					Value: strings.Join(GetEditDifference(event.BeforeUpdate.Content, event.Content), "\n"),
				})
			}
		} else {
			embed.Description += "\nThis message was not tracked, so some info is unknown"
		}

		bot.SendEmbedInLogChannel(event.GuildID, &embed)
	})
	bot.Sess.AddHandler(func(_ *discordgo.Session, event *discordgo.MessageDelete) {
		if event.Author != nil && event.Author.Bot {
			return
		}

		if event.BeforeDelete == nil {
			// get message from database (if exists)
			msg, err := bot.GetFromMessageDatabase(event.Message.ID)
			if err != nil {
				fmt.Printf("Error getting message from database: %s\n", err)
			} else {
				event.BeforeDelete = msg
			}
		}

		defer func() {
			// update message in database
			if err := bot.DelFromMessageDatabase(event.Message.ID); err != nil {
				fmt.Printf("Error deleting from message database: %s\n", err)
				return
			}
		}()

		author := event.Author
		if event.Message != nil && author == nil {
			author = event.Message.Author
		}
		if event.BeforeDelete != nil && author == nil {
			author = event.BeforeDelete.Author
		}

		if author != nil && author.Bot {
			return
		}

		msg := event.Message
		if event.BeforeDelete != nil {
			msg = event.BeforeDelete
		}

		embed := bot.CreateMessageEventTemplate("Message Delete", 0xFF5050, author, msg, true)

		if event.BeforeDelete == nil {
			embed.Description = fmt.Sprintf("Channel: <#%s> (`%s`)", event.Message.ChannelID, event.Message.ChannelID)
			embed.Description += fmt.Sprintf("\nMessage ID: `%s`\nThis message was not tracked, so some info is unknown", event.Message.ID)
		} else {
			embed.Fields = append(embed.Fields, &discordgo.MessageEmbedField{
				Name:  "Content",
				Value: event.BeforeDelete.Content,
			})
		}

		bot.SendEmbedInLogChannel(event.GuildID, &embed)
	})
}
