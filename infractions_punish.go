package main

import (
	"fmt"
	"slices"
	"strings"

	"github.com/graysus/discordgo"
)

const MUTE_DENY_PERMISSIONS = discordgo.PermissionSendMessages |
	discordgo.PermissionSendMessagesInThreads |
	discordgo.PermissionCreatePrivateThreads |
	discordgo.PermissionCreatePublicThreads |
	discordgo.PermissionSendPolls |
	discordgo.PermissionAttachFiles |
	discordgo.PermissionEmbedLinks |
	discordgo.PermissionVoiceConnect |
	discordgo.PermissionManageChannels |
	discordgo.PermissionManageThreads |
	discordgo.PermissionAddReactions |
	discordgo.PermissionManageRoles |
	discordgo.PermissionManageWebhooks |
	discordgo.PermissionUseExternalEmojis |
	discordgo.PermissionUseExternalApps |
	discordgo.PermissionUseExternalSounds |
	discordgo.PermissionUseExternalStickers |
	discordgo.PermissionMentionEveryone |
	discordgo.PermissionManageMessages |
	(1 << 51) | // PIN_MESSAGES
	(1 << 52) | // BYPASS_SLOWMODE
	discordgo.PermissionSendTTSMessages |
	discordgo.PermissionSendVoiceMessages |
	discordgo.PermissionUseApplicationCommands |
	discordgo.PermissionUseEmbeddedActivities

func (bot *Bot) CreatePunishment(infraction *Infraction, severity_override bool, purge_days int) (string, error) {
	defSeverity := 1
	verb := "Punished " + infraction.InfractionType
	durationBased := false
	purgeTemps := []string{}

	switch infraction.InfractionType {
	case "note", "tempunban":
		defSeverity = 0
	case "unban":
		defSeverity = 0
		verb = "Unbanned"
		purgeTemps = append(purgeTemps, "tempban")
	case "warn":
		defSeverity = 1
	case "kick":
		defSeverity = 3
		verb = "Kicked"
	case "softban":
		defSeverity = 3
		verb = "Softbanned"
	case "tempban":
		defSeverity = 4
		verb = "Tempbanned"
		durationBased = true
		purgeTemps = append(purgeTemps, "tempban")
	case "ban":
		defSeverity = 5
		verb = "Banned"
		purgeTemps = append(purgeTemps, "tempban")
	case "bonk":
		defSeverity = 10000
		durationBased = true
	}

	if !severity_override {
		infraction.Severity = defSeverity
	}

	// look for existing expiries and remove them
	if len(purgeTemps) > 0 {
		resolves, err := bot.GetResolvesOfGuildUser(infraction.GID, infraction.UID)
		if err != nil {
			fmt.Printf("Error removing temporary punishments: %s\n", err)
			resolves = []*InfractionResolve{}
		}
		for _, i := range resolves {
			if slices.Contains(purgeTemps, i.InfractionType) {
				// remove the infraction
				bot.DeleteInfractionResolveByCaseID(i.GID, i.CaseID)
			}
		}
	}

	caseid, err := bot.CreateInfraction(infraction)
	if err != nil {
		return "", err
	}
	if durationBased {
		_, err := bot.CreateInfractionResolve(infraction.Resolve())
		if err != nil {
			return "", err
		}
	}

	fullMessage := verb
	if infraction.ModeratorUID != "" {
		fullMessage += " by " + infraction.ModeratorUID
	}
	if durationBased {
		fullMessage += " for " + FmtDuration(infraction.Duration)
	}
	fullMessage += ": " + infraction.Reason

	if infraction.InfractionType == "tempunban" {
		// already includes the necessary info
		fullMessage = infraction.Reason
	}

	switch infraction.InfractionType {
	case "note", "warn":
		// do nothing
	case "ban", "tempban":
		err = bot.Sess.GuildBanCreateWithReason(infraction.GID, infraction.UID, fullMessage, purge_days)
		if err != nil {
			return "", err
		}
	case "unban", "tempunban":
		err = bot.Sess.GuildBanDelete(infraction.GID, infraction.UID, discordgo.WithAuditLogReason(fullMessage))
		if err != nil {
			return "", err
		}
	case "kick":
		err = bot.Sess.GuildMemberDelete(infraction.GID, infraction.UID, discordgo.WithAuditLogReason(fullMessage))
		if err != nil {
			return "", err
		}
	case "softban":
		err = bot.Sess.GuildBanCreateWithReason(infraction.GID, infraction.UID, fullMessage, purge_days)
		if err != nil {
			return "", err
		}
		// TODO: notify mods upon failure
		err = bot.Sess.GuildBanDelete(infraction.GID, infraction.UID, discordgo.WithAuditLogReason(fullMessage))
		if err != nil {
			return "", err
		}
	}

	return caseid, nil
}

func (bot *Bot) CreateBan(infraction *Infraction, severity_override bool, purge_days int) (string, error) {
	infraction.InfractionType = "ban"
	return bot.CreatePunishment(infraction, severity_override, purge_days)
}

func (bot *Bot) CreateTempBan(infraction *Infraction, severity_override bool, purge_days int) (string, error) {
	infraction.InfractionType = "tempban"
	return bot.CreatePunishment(infraction, severity_override, purge_days)
}

func (bot *Bot) CreateUnban(infraction *Infraction, severity_override bool) (string, error) {
	infraction.InfractionType = "unban"
	return bot.CreatePunishment(infraction, severity_override, 0)
}

// Should not be used outside of ban expiry
func (bot *Bot) CreateTempUnban(infraction *Infraction, severity_override bool) (string, error) {
	infraction.InfractionType = "tempunban"
	return bot.CreatePunishment(infraction, severity_override, 0)
}

func (bot *Bot) CreateSoftban(infraction *Infraction, severity_override bool, purge_days int) (string, error) {
	infraction.InfractionType = "softban"
	return bot.CreatePunishment(infraction, severity_override, purge_days)
}

func (bot *Bot) CreateKick(infraction *Infraction, severity_override bool) (string, error) {
	infraction.InfractionType = "kick"
	return bot.CreatePunishment(infraction, severity_override, 0)
}

func (bot *Bot) CreateWarn(infraction *Infraction, severity_override bool) (string, error) {
	infraction.InfractionType = "warn"
	return bot.CreatePunishment(infraction, severity_override, 0)
}

func (bot *Bot) CreateNote(infraction *Infraction, severity_override bool) (string, error) {
	infraction.InfractionType = "note"
	return bot.CreatePunishment(infraction, severity_override, 0)
}

func (bot *Bot) CreateBonk(infraction *Infraction, severity_override bool) (string, error) {
	infraction.InfractionType = "bonk"
	return bot.CreatePunishment(infraction, severity_override, 0)
}

func (bot *Bot) MuteRoleOfGuild(gid string) (*discordgo.Role, error) {
	muteroleID, err := bot.QueryGuildConfig(gid, "muterole")
	if err != nil {
		return nil, err
	}

	muteroleID = strings.TrimSpace(muteroleID)
	if muteroleID != "" {
		muterole, err := bot.Sess.State.Role(gid, muteroleID)
		if err == discordgo.ErrStateNotFound {
			muterole, err = bot.Sess.GuildRole(gid, muteroleID)
		}
		if err != nil {
			return nil, err
		}
		return muterole, nil
	}

	falsevalue := false
	grayvalue := 0x808080
	muterole, err := bot.Sess.GuildRoleCreate(gid, &discordgo.RoleParams{
		Name:  "Muted",
		Color: &grayvalue,

		Hoist:       &falsevalue,
		Mentionable: &falsevalue,
	})
	if err != nil {
		return nil, err
	}

	err = bot.ModifyGuildConfig(gid, "muterole", muterole.ID)
	if err != nil {
		// try to delete role before exiting
		bot.Sess.GuildRoleDelete(gid, muterole.ID)
		return nil, err
	}

	return muterole, nil
}

func (bot *Bot) SetupMuteRole(gid string, muterole *discordgo.Role) error {
	channels, err := bot.Sess.GuildChannels(gid)
	if err != nil {
		return err
	}

	for _, channel := range channels {
		// these channels should not be overridden
		switch channel.Type {
		case discordgo.ChannelTypeDM,
			discordgo.ChannelTypeGroupDM,
			discordgo.ChannelTypeGuildDirectory,
			discordgo.ChannelTypeGuildNewsThread,
			discordgo.ChannelTypeGuildPublicThread,
			discordgo.ChannelTypeGuildPrivateThread:
			continue

		}

		if channel.Flags&(1<<17) != 0 {
			continue
		}

		// check if already synced
		overrideExists := false
		for _, over := range channel.PermissionOverwrites {
			if over.Type != discordgo.PermissionOverwriteTypeRole {
				continue
			}
			if over.ID == muterole.ID {
				overrideExists = true
				break
			}
		}

		// we don't care if the permissions actually prevent talking,
		// if an override is already present it should be kept
		if overrideExists {
			continue
		}

		// case: override does not exist
		overwrites := channel.PermissionOverwrites
		overwrite := discordgo.PermissionOverwrite{
			ID:    muterole.ID,
			Type:  discordgo.PermissionOverwriteTypeRole,
			Allow: 0,
			Deny:  MUTE_DENY_PERMISSIONS,
		}

		overwrites = append(overwrites, &overwrite)

		_, err := bot.Sess.ChannelEdit(channel.ID, &discordgo.ChannelEdit{
			PermissionOverwrites: overwrites,
		})

		if err != nil {
			return err
		}
	}

	return nil
}
