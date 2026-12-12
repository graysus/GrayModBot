package main

import (
	"bytes"
	"encoding/base64"
	"errors"
	"log"
	"math/rand"
	"strconv"
	"strings"
	"time"

	"github.com/graysus/discordgo"
)

type Infraction struct {
	GID, UID, ModeratorUID, ChannelID, CaseID string

	InfractionType, Reason string

	Severity  int
	Timestamp uint64
}

var ErrUnpopulatedFieldsInfraction error = errors.New("Unpopulated fields for infraction")
var ErrCaseExists error = errors.New("Case with specified ID already exists")

func (bot *Bot) GetInfractionByCaseID(gid string, caseid string) (*Infraction, error) {
	infraction := Infraction{}

	res, err := bot.DB.Query("select uid, severity, moderator_uid, channel_id, infraction_type, reason, timestamp from infractions where gid = :1 and caseid = :2", gid, caseid)
	if err != nil {
		return nil, err
	}
	defer res.Close()

	if !res.Next() {
		return nil, nil
	}

	if err := res.Err(); err != nil {
		return nil, err
	}

	err = res.Scan(&infraction.UID, &infraction.Severity, &infraction.ModeratorUID, &infraction.ChannelID, &infraction.InfractionType, &infraction.Reason, &infraction.Timestamp)
	if err != nil {
		return nil, err
	}

	infraction.GID = gid
	infraction.CaseID = caseid

	return &infraction, nil
}

func (bot *Bot) gencaseid(gid string) (string, error) {
	caseEncoding := base64.NewEncoding("0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ-=")
	for {
		// a lot of steps to get here
		num := rand.Uint64()
		rndstream := []byte{
			byte(num & 0xff), byte((num >> 8) & 0xff), byte((num >> 16) & 0xff), byte((num >> 24) & 0xff),
			byte((num >> 32) & 0xff), byte((num >> 40) & 0xff), byte((num >> 48) & 0xff), byte((num >> 56) & 0xff),
			255,
		}

		output := bytes.NewBufferString("")

		caseEncoder := base64.NewEncoder(caseEncoding, output)
		defer caseEncoder.Close()

		_, err := caseEncoder.Write(rndstream)
		if err != nil {
			return "", err
		}

		// create the case id from the output
		caseid := output.String()

		// check if any such case exists
		infr, err := bot.GetInfractionByCaseID(gid, caseid)

		if err != nil {
			return "", err
		}

		// if not, return the found ID
		if infr == nil {
			return caseid, nil
		}
	}
}

func (bot *Bot) CreateInfraction(infraction *Infraction) (caseid string, err error) {
	caseid = ""

	if infraction.GID == "" || infraction.UID == "" || infraction.InfractionType == "" {
		return "", ErrUnpopulatedFieldsInfraction
	}

	if infraction.CaseID == "" {
		caseid, err = bot.gencaseid(infraction.GID)
		if err != nil {
			caseid = ""
			return
		}
		infraction.CaseID = caseid
		caseid = ""
	} else {
		infr, err := bot.GetInfractionByCaseID(infraction.GID, infraction.CaseID)
		if err != nil {
			return "", err
		}

		if infr != nil {
			return "", ErrCaseExists
		}
	}

	if infraction.Timestamp == 0 {
		infraction.Timestamp = uint64(time.Now().UnixMilli())
	}

	res, err := bot.DB.Query("insert into infractions "+
		"(gid, uid, moderator_uid, channel_id, caseid, infraction_type, reason, severity, timestamp) "+
		"values (:1, :2, :3, :4, :5, :6, :7, :8, :9)",

		infraction.GID, infraction.UID, infraction.ModeratorUID, infraction.ChannelID, infraction.CaseID,
		infraction.InfractionType, infraction.Reason, infraction.Severity, infraction.Timestamp,
	)
	if err != nil {
		return
	}
	defer res.Close()

	res.Columns()

	caseid = infraction.CaseID

	// Find modlog and record infraction
	modlogID, err := bot.QueryGuildConfig(infraction.GID, "moderator.log")
	if err != nil {
		// TODO: undo infraction on failure
		return
	}
	err = bot.RecordModlog(modlogID, infraction)
	if err != nil {
		// TODO: undo infraction on failure
		return
	}

	return
}

func (bot *Bot) RecordModlog(modlogID string, infraction *Infraction) error {
	shownReason := "No reason provided."
	if strings.TrimSpace(infraction.Reason) != "" {
		shownReason = infraction.Reason
	}

	userObj, err := bot.Sess.User(infraction.UID)
	if err != nil {
		return err
	}

	username := userObj.Username

	modname := ""

	if infraction.ModeratorUID != "" {
		modObj, err := bot.Sess.User(infraction.ModeratorUID)
		if err != nil {
			return err
		}

		modname = modObj.Username
	}

	timestamp := time.UnixMilli(int64(infraction.Timestamp)).Format(time.RFC3339)

	embed := discordgo.MessageEmbed{
		Title: "Case " + infraction.CaseID,
		Author: &discordgo.MessageEmbedAuthor{
			Name: modname,
		},
		Timestamp: timestamp,
		Fields: []*discordgo.MessageEmbedField{
			{
				Name:  "User",
				Value: username + " (`" + infraction.UID + "`)",
			},
		},
	}

	if infraction.ModeratorUID != "" {
		embed.Fields = append(embed.Fields, &discordgo.MessageEmbedField{
			Name:  "Moderator",
			Value: modname + " (`" + infraction.ModeratorUID + "`)",
		})
	}

	embed.Fields = append(embed.Fields, &discordgo.MessageEmbedField{
		Name:  "Reason",
		Value: shownReason,
	})

	embed.Footer = &discordgo.MessageEmbedFooter{
		Text: "Severity level " + strconv.Itoa(infraction.Severity),
	}

	switch infraction.InfractionType {
	case "ban":
		embed.Color = 0xFF5050
		embed.Title += " - Ban"
	case "unban":
		embed.Color = 0x808080
		embed.Title += " - Unban"
	case "warn":
		embed.Color = 0xFFFF50
		embed.Title += " - Warn"
	case "note":
		embed.Color = 0x808080
		embed.Title += " - Note"
	case "softban":
		embed.Color = 0xFFA050
		embed.Title += " - Softban"
	case "kick":
		embed.Color = 0xFFA050
		embed.Title += " - Kick"

	default:
		embed.Title += " - Infraction type " + infraction.InfractionType
	}

	modlog_channel, err := bot.Sess.State.Channel(modlogID)
	if err == discordgo.ErrStateNotFound {
		modlog_channel, err = bot.Sess.Channel(modlogID)
	}
	if err != nil {
		return err
	}

	// TODO: warn moderators
	if modlog_channel.GuildID != infraction.GID {
		return nil
	}

	components := []discordgo.MessageComponent{}

	if infraction.InfractionType == "ban" {
		components = append(components, discordgo.ActionsRow{
			Components: []discordgo.MessageComponent{
				discordgo.Button{
					CustomID: "unban",
					Label:    "Unban",
					Style:    discordgo.DangerButton,
					Disabled: false,
				},
			},
		})
	}

	m, err := bot.Sess.ChannelMessageSendComplex(modlogID, &discordgo.MessageSend{
		Embeds: []*discordgo.MessageEmbed{
			&embed,
		},
		Components: components,
	})

	if err != nil {
		return err
	}

	// record db entry
	res, err := bot.DB.Query("insert into infraction_log_messages "+
		"(gid, caseid, modlog_id, modlog_message_id) "+
		"values (:1, :2, :3, :4)",

		infraction.GID, infraction.CaseID, modlogID, m.ID,
	)

	if err != nil {
		return err
	}
	defer res.Close()

	res.Columns()
	return nil
}

func (bot *Bot) CreateBan(infraction *Infraction, severity_override bool, purge_days int) (string, error) {
	if !severity_override {
		infraction.Severity = 5
	}
	infraction.InfractionType = "ban"

	caseid, err := bot.CreateInfraction(infraction)
	if err != nil {
		return "", err
	}
	err = bot.Sess.GuildBanCreateWithReason(infraction.GID, infraction.UID, "Banned by "+infraction.ModeratorUID+": "+infraction.Reason, purge_days)
	if err != nil {
		return "", err
	}
	return caseid, nil
}

func (bot *Bot) CreateUnban(infraction *Infraction, severity_override bool) (string, error) {
	if !severity_override {
		infraction.Severity = 0
	}
	infraction.InfractionType = "unban"

	caseid, err := bot.CreateInfraction(infraction)
	if err != nil {
		return "", err
	}
	err = bot.Sess.GuildBanDelete(infraction.GID, infraction.UID, discordgo.WithAuditLogReason("Unbanned by "+infraction.ModeratorUID+": "+infraction.Reason))
	if err != nil {
		return "", err
	}
	return caseid, nil
}

func (bot *Bot) CreateSoftban(infraction *Infraction, severity_override bool, purge_days int) (string, error) {
	if !severity_override {
		infraction.Severity = 3
	}
	infraction.InfractionType = "softban"

	caseid, err := bot.CreateInfraction(infraction)
	if err != nil {
		return "", err
	}
	err = bot.Sess.GuildBanCreateWithReason(infraction.GID, infraction.UID, "Softbanned by "+infraction.ModeratorUID+": "+infraction.Reason, purge_days)
	if err != nil {
		return "", err
	}
	// TODO: notify mods upon failure
	err = bot.Sess.GuildBanDelete(infraction.GID, infraction.UID, discordgo.WithAuditLogReason("Softbanned by "+infraction.ModeratorUID+": "+infraction.Reason))
	if err != nil {
		return "", err
	}
	return caseid, nil
}

func (bot *Bot) CreateKick(infraction *Infraction, severity_override bool) (string, error) {
	if !severity_override {
		infraction.Severity = 3
	}
	infraction.InfractionType = "kick"

	caseid, err := bot.CreateInfraction(infraction)
	if err != nil {
		return "", err
	}
	err = bot.Sess.GuildMemberDelete(infraction.GID, infraction.UID, discordgo.WithAuditLogReason("Kicked by "+infraction.ModeratorUID+": "+infraction.Reason))
	if err != nil {
		return "", err
	}
	return caseid, nil
}

func (bot *Bot) CreateWarn(infraction *Infraction, severity_override bool) (string, error) {
	if !severity_override {
		infraction.Severity = 1
	}
	infraction.InfractionType = "warn"

	caseid, err := bot.CreateInfraction(infraction)
	if err != nil {
		return "", err
	}
	return caseid, nil
}

func (bot *Bot) CreateNote(infraction *Infraction, severity_override bool) (string, error) {
	if !severity_override {
		infraction.Severity = 0
	}
	infraction.InfractionType = "note"

	caseid, err := bot.CreateInfraction(infraction)
	if err != nil {
		return "", err
	}
	return caseid, nil
}

func (bot *Bot) CaseIDOfLogMessage(gid string, channelID string, messageID string) (string, error) {
	// Step 1. Get case ID from message
	res, err := bot.DB.Query("select caseid from infraction_log_messages where gid = :1 and modlog_id = :2 and modlog_message_id = :3", gid, channelID, messageID)
	if err != nil {
		log.Printf("Error querying unban button data: %s\n", err)
		return "", err
	}
	defer res.Close()

	if !res.Next() {
		// No associated case ID
		return "", nil
	}

	if err := res.Err(); err != nil {
		log.Printf("Error querying unban button data: %s\n", err)
		return "", err
	}

	var caseid string
	if err := res.Scan(&caseid); err != nil {
		log.Printf("Error querying unban button data: %s\n", err)
		return "", err
	}

	return caseid, nil
}

func (bot *Bot) CreateUnbanButton(disabled bool) *[]discordgo.MessageComponent {
	return &[]discordgo.MessageComponent{
		discordgo.ActionsRow{
			Components: []discordgo.MessageComponent{
				discordgo.Button{
					CustomID: "unban",
					Label:    "Unban",
					Style:    discordgo.DangerButton,
					Disabled: disabled,
				},
			},
		},
	}
}
