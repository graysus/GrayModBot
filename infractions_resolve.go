package main

import (
	"errors"
	"log"
	"time"
)

type InfractionResolve struct {
	GID, UID, CaseID string

	InfractionType string

	StartTime time.Time
	Duration  time.Duration
}

var ErrUnpopulatedFieldsInfractionResolve error = errors.New("Unpopulated fields for infraction resolve")
var ErrInfractionResolveExists error = errors.New("Infraction resolve entry with specified ID already exists")
var ErrInfractionNotExists error = errors.New("Infraction does not exist")

func (bot *Bot) GetInfractionResolveByCaseID(gid string, caseid string) (*InfractionResolve, error) {
	resolve := InfractionResolve{}

	res, err := bot.DB.Query("select uid, infraction_type, start_time, duration "+
		"from temporary_punishments where gid = :1 and caseid = :2 and scope = :3",
		gid, caseid, bot.GetScopeString())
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

	var StartTime, Duration int64
	err = res.Scan(&resolve.UID, &resolve.InfractionType, &StartTime, &Duration)

	resolve.StartTime = time.UnixMilli(StartTime)
	resolve.Duration = time.Millisecond * time.Duration(Duration)

	if err != nil {
		return nil, err
	}

	resolve.GID = gid
	resolve.CaseID = caseid

	return &resolve, nil
}

func (bot *Bot) DBDeleteInfractionResolveByCaseID(gid string, caseid string) error {
	res, err := bot.DB.Query("delete from temporary_punishments where gid = :1 and caseid = :2 and scope = :3",
		gid, caseid, bot.GetScopeString())
	if err != nil {
		return err
	}
	defer res.Close()
	return nil
}

func (bot *Bot) DeleteInfractionResolveByCaseID(gid string, caseid string) error {
	err := bot.DBDeleteInfractionResolveByCaseID(gid, caseid)
	if err != nil {
		return err
	}
	rs := bot.ResolvesState
	rs.Lock()
	defer rs.Unlock()

	delete(rs.Resolves, caseid)

	return nil
}

func (bot *Bot) CreateInfractionResolve(resolve *InfractionResolve) (caseid string, err error) {
	caseid = ""

	if resolve.GID == "" || resolve.UID == "" || resolve.InfractionType == "" || resolve.CaseID == "" || resolve.Duration == 0 {
		return "", ErrUnpopulatedFieldsInfractionResolve
	}

	{
		infr, err := bot.GetInfractionResolveByCaseID(resolve.GID, resolve.CaseID)
		if err != nil {
			return "", err
		}

		if infr != nil {
			return "", ErrInfractionResolveExists
		}
	}

	infr, err := bot.GetInfractionByCaseID(resolve.GID, resolve.CaseID)
	if err != nil {
		return "", err
	}

	if infr == nil {
		return "", ErrInfractionNotExists
	}

	if resolve.StartTime.IsZero() {
		resolve.StartTime = time.Now()
	}

	res, err := bot.DB.Query("insert into temporary_punishments "+
		"(gid, uid, caseid, infraction_type, start_time, duration, scope) "+
		"values (:1, :2, :3, :4, :5, :6, :7)",

		resolve.GID, resolve.UID, resolve.CaseID,
		resolve.InfractionType, resolve.StartTime.UnixMilli(), int64(resolve.Duration/time.Millisecond),
		bot.GetScopeString(),
	)
	if err != nil {
		return
	}
	defer res.Close()

	caseid = resolve.CaseID
	bot.LoadResolve(resolve)

	return
}

func (bot *Bot) LoadResolve(resolve *InfractionResolve) {
	if resolve.TimeToResolve() < time.Minute*15 {
		rs := bot.ResolvesState
		rs.Lock()
		bot.ResolvesState.Resolves[resolve.CaseID] = *resolve
		rs.Unlock()
	}
}

func (bot *Bot) GetResolvesOfGuildUser(gid string, uid string) ([]*InfractionResolve, error) {
	res, err := bot.DB.Query(
		"select caseid, infraction_type, start_time, duration from temporary_punishments where gid = :1 and uid = :2 and scope = :3",
		gid, uid, bot.GetScopeString())
	if err != nil {
		return nil, err
	}

	defer res.Close()

	rs := bot.ResolvesState

	rs.Lock()
	defer rs.Unlock()

	resolves := []*InfractionResolve{}

	for res.Next() {
		if err := res.Err(); err != nil {
			return nil, err
		}

		resolve := &InfractionResolve{
			GID: gid,
			UID: uid,
		}
		var StartTime, Duration int64

		if err := res.Scan(&resolve.CaseID, &resolve.InfractionType, &StartTime, &Duration); err != nil {
			return nil, err
		}

		resolve.StartTime = time.UnixMilli(StartTime)
		resolve.Duration = time.Millisecond * time.Duration(Duration)

		resolves = append(resolves, resolve)
	}

	return resolves, nil
}

func (bot *Bot) LoadAllResolves() error {
	res, err := bot.DB.Query(
		"select gid, uid, caseid, infraction_type, start_time, duration from temporary_punishments where start_time + duration < :1 and scope = :2",
		time.Now().Add(-15*time.Minute), bot.GetScopeString())
	if err != nil {
		return err
	}

	defer res.Close()

	rs := bot.ResolvesState

	rs.Lock()
	defer rs.Unlock()

	for res.Next() {
		if err := res.Err(); err != nil {
			return err
		}

		resolve := &InfractionResolve{}
		var StartTime, Duration int64

		if err := res.Scan(&resolve.GID, &resolve.UID, &resolve.CaseID, &resolve.InfractionType, &StartTime, &Duration); err != nil {
			return err
		}

		resolve.StartTime = time.UnixMilli(StartTime)
		resolve.Duration = time.Millisecond * time.Duration(Duration)

		rs.Resolves[resolve.CaseID] = *resolve
	}

	return nil
}

func (infr *Infraction) Resolve() *InfractionResolve {
	return &InfractionResolve{
		UID:            infr.UID,
		GID:            infr.GID,
		CaseID:         infr.CaseID,
		InfractionType: infr.InfractionType,
		StartTime:      time.UnixMilli(int64(infr.Timestamp)),
	}
}

func (infr *Infraction) ResolveD(duration time.Duration) *InfractionResolve {
	return &InfractionResolve{
		UID:            infr.UID,
		GID:            infr.GID,
		CaseID:         infr.CaseID,
		InfractionType: infr.InfractionType,
		StartTime:      time.UnixMilli(int64(infr.Timestamp)),
		Duration:       duration,
	}
}

func (resolve *InfractionResolve) TimeToResolve() time.Duration {
	return time.Until(resolve.StartTime.Add(resolve.Duration))
}

func (bot *Bot) OnResolveExpiry(resolve InfractionResolve) {
	switch resolve.InfractionType {
	case "bonk":
		infr, err := bot.GetInfractionByCaseID(resolve.GID, resolve.CaseID)
		if err != nil {
			log.Printf("Error resolving bonk: %s\n", err)
			return
		}

		_, err = bot.Sess.ChannelMessageSend(infr.ChannelID, "User "+resolve.UID+" was unbonked!!!")
		if err != nil {
			log.Printf("Error resolving bonk: %s\n", err)
			return
		}
	case "tempban":
		_, err := bot.CreateTempUnban(&Infraction{
			GID:    resolve.GID,
			UID:    resolve.UID,
			Reason: "Temporary ban expiry (original case " + resolve.CaseID + ")",
		}, false)
		if err != nil {
			log.Printf("Error unbanning: %s\n", err)
		}
	}
}

func InitInfractionsResolve(bot *Bot) {
	go func() {
		for {
			bot.LoadAllResolves()
			time.Sleep(5 * time.Minute)
		}
	}()

	go func() {
		rs := bot.ResolvesState
		for {
			rs.Lock()

			resolveQueue := []InfractionResolve{}
			for _, resolve := range rs.Resolves {
				if resolve.TimeToResolve() < 0 {
					resolveQueue = append(resolveQueue, resolve)
				}
			}

			for _, resolve := range resolveQueue {
				delete(rs.Resolves, resolve.CaseID)
				bot.DBDeleteInfractionResolveByCaseID(resolve.GID, resolve.CaseID)
			}

			rs.Unlock()

			for _, resolve := range resolveQueue {
				bot.OnResolveExpiry(resolve)
			}

			time.Sleep(10 * time.Second)
		}
	}()
}
