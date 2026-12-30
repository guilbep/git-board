package httpapi

import (
	"context"
	"errors"
	"net/http"

	"github.com/guilbep/git-board/app"
	"github.com/guilbep/git-board/home"
)

// What home's Settings page has beside the folder, the programs, the theme
// and the refresh: a start with the computer, the notifications and the
// logins of the forges. "git board home settings" and "home login" are the same.

type homeSwitch struct {
	On  bool `json:"on"`
	Can bool `json:"can"` // it can be changed on this computer
}

type homeSettingsRes struct {
	AtLogin       homeSwitch `json:"at_login"`
	Notifications homeSwitch `json:"notifications"`
}

func (s *homeServer) settings(context.Context, struct{}) (homeSettingsRes, error) {
	on, can := home.AtLogin()
	return homeSettingsRes{homeSwitch{on, can && s.o.Install != nil}, homeSwitch{home.Notifies(s.o.Notify), s.o.Say != nil}}, nil
}

type homeSetReq struct {
	AtLogin       *bool `json:"at_login"` // none: it stays as it is
	Notifications *bool `json:"notifications"`
}

func (s *homeServer) set(ctx context.Context, r homeSetReq) (homeSettingsRes, error) {
	if err := runsCode(ctx, "a setting is changed"); err != nil {
		return homeSettingsRes{}, err
	}
	if r.AtLogin != nil {
		if s.o.Install == nil {
			return homeSettingsRes{}, errors.New("this home can't be started with the computer")
		}
		if err := s.o.Install.StartAtLogin(*r.AtLogin); err != nil {
			return homeSettingsRes{}, on("at_login", err)
		}
	}
	if r.Notifications != nil {
		if err := home.SetNotifies(ctx, *r.Notifications); err != nil {
			return homeSettingsRes{}, err
		}
		select {
		case s.wake <- struct{}{}:
		default:
		}
	}
	return s.settings(ctx, struct{}{})
}

// sayOne shows a notification, so that a person sees whether they come.
func (s *homeServer) sayOne(ctx context.Context, _ struct{}) (struct{}, error) {
	if err := runsCode(ctx, "a notification is shown"); err != nil {
		return struct{}{}, err
	}
	if s.o.Say == nil {
		return struct{}{}, errors.New("this home shows no notifications")
	}
	return struct{}{}, s.o.Say(s.ctx, "This is how git-board tells you what is new.", "") // not the request's: it can be clicked for an hour
}

func (s *homeServer) hostLogins(ctx context.Context, _ struct{}) (items[app.HostLogin], error) {
	all, err := s.o.Home.Logins(ctx)
	return items[app.HostLogin]{Items: all}, err
}

// homeTokenReq is a token to keep in git's credential helper: read from the
// body alone, never logged, never answered.
type homeTokenReq struct {
	Host  string `json:"host"`
	Kind  string `json:"kind"` // "" where the host says it
	Token string `json:"token"`
}

func (s *homeServer) keepToken(ctx context.Context, r homeTokenReq) (app.HostLogin, error) {
	if err := runsCode(ctx, "a token is kept"); err != nil {
		return app.HostLogin{}, err
	}
	host, kind, err := home.ParseHost(r.Host, r.Kind)
	if err != nil {
		return app.HostLogin{}, on("host", err)
	}
	login, err := app.KeepToken(ctx, host, kind, r.Token)
	return app.HostLogin{Host: host, Kind: kind, Login: login}, on("token", err)
}

func (s *homeServer) startDeviceAtHost(ctx context.Context, r homeTokenReq) (Reply, error) {
	if err := runsCode(ctx, "a login starts"); err != nil {
		return Reply{}, err
	}
	host, kind, err := home.ParseHost(r.Host, r.Kind)
	if err != nil {
		return Reply{}, on("host", err)
	}
	d, err := app.StartDeviceAt(ctx, host, kind)
	if err != nil {
		return Reply{}, on("host", err)
	}
	return Reply{Status: http.StatusAccepted, Body: s.device.wait(s.ctx, host, d, func(login string) {
		s.o.Log.Info("a token was stored from the device flow", "host", host, "login", login)
	})}, nil
}

func (s *homeServer) deviceAtHost(context.Context, struct{}) (deviceRes, error) {
	return s.device.now(), nil
}
