package main

import (
	"strings"
	"time"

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

func (bot *Bot) CreateTempBan(infraction *Infraction, severity_override bool, purge_days int, duration time.Duration) (string, error) {
	if !severity_override {
		infraction.Severity = 4
	}
	infraction.InfractionType = "tempban"
	caseid, err := bot.CreateInfraction(infraction)
	if err != nil {
		return "", err
	}
	err = bot.Sess.GuildBanCreateWithReason(infraction.GID, infraction.UID, "Tempbanned by "+infraction.ModeratorUID+" for "+FmtDuration(duration)+": "+infraction.Reason, purge_days)
	if err != nil {
		return "", err
	}
	_, err = bot.CreateInfractionResolve(infraction.ResolveD(duration))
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

	// look for existing ban expiries and remove them
	resolves, err := bot.GetResolvesOfGuildUser(infraction.GID, infraction.UID)
	for _, i := range resolves {
		if i.InfractionType == "tempban" {
			// remove the infraction
			bot.DeleteInfractionResolveByCaseID(i.GID, i.CaseID)
		}
	}

	return caseid, nil
}

// Should not be used outside of ban expiry
func (bot *Bot) CreateTempUnban(infraction *Infraction, severity_override bool) (string, error) {
	if !severity_override {
		infraction.Severity = 0
	}
	infraction.InfractionType = "tempunban"

	caseid, err := bot.CreateInfraction(infraction)
	if err != nil {
		return "", err
	}
	err = bot.Sess.GuildBanDelete(infraction.GID, infraction.UID, discordgo.WithAuditLogReason(infraction.Reason))
	if err != nil {
		return "", err
	}
	// the infraction is already removed by the expiry code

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

func (bot *Bot) CreateBonk(infraction *Infraction, severity_override bool, duration time.Duration) (string, error) {
	if !severity_override {
		infraction.Severity = 10000
	}
	infraction.InfractionType = "bonk"

	caseid, err := bot.CreateInfraction(infraction)
	if err != nil {
		return "", err
	}
	_, err = bot.CreateInfractionResolve(infraction.ResolveD(duration))
	if err != nil {
		return "", err
	}

	return caseid, nil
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
