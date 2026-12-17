package xtime

import (
	"fmt"
	"github.com/MosaviOrg/Mosavi-Api-Service/internal/pkg/log"
	"time"
)

const DateFormatter = "2006-01-02"

type Date time.Time

func XTimeToDate(date Time) Date {
	x, _ := time.ParseInLocation(fmt.Sprintf("%s", DateFormatter), date.String(), time.Local)
	d := Date(x)
	return d
}

func TimeToDate(date time.Time) Date {
	t := date.Format(DateFormatter)
	x, _ := time.ParseInLocation(fmt.Sprintf("%s", DateFormatter), t, time.Local)
	d := Date(x)
	return d
}

func (d Date) String() string {
	return time.Time(d).Format(DateFormatter)
}

func (d *Date) UnmarshalJSON(value []byte) (err error) {
	x, er := time.ParseInLocation(fmt.Sprintf("%q", DateFormatter), string(value), time.Local)
	if er != nil {
		// client input; the error is not returned (existing behaviour: the zero date is used)
		log.Debugf("parse date failed, layout=%s, using the zero date", DateFormatter)
	}
	*d = Date(x)
	return nil
}

func (d *Date) MarshalJSON() ([]byte, error) {
	return []byte(fmt.Sprintf("%q", d.String())), nil
}

func (d *Date) UnmarshalText(data []byte) error {
	x, er := time.ParseInLocation(fmt.Sprintf("%s", DateFormatter), string(data), time.Local)
	*d = Date(x)
	return er
}

func (d *Date) MarshalText() ([]byte, error) {
	return []byte(fmt.Sprintf("%s", d.String())), nil
}

func (d Date) Time() time.Time {
	return time.Time(d)
}

func (d Date) TimePtr() *time.Time {
	t := time.Time(d)
	if !t.IsZero() {
		return &t
	} else {
		return nil
	}
}

const TimeFormatter = "2006-01-02 15:04:05"

type Time time.Time

func (t Time) String() string {
	return time.Time(t).Format(TimeFormatter)
}

func (t *Time) UnmarshalJSON(value []byte) (err error) {
	x, er := time.ParseInLocation(fmt.Sprintf("%q", TimeFormatter), string(value), time.Local)
	if er != nil {
		// client input; the error is not returned (existing behaviour: the zero time is used)
		log.Debugf("parse time failed, layout=%s, using the zero time", TimeFormatter)
	}
	*t = Time(x)
	return nil
}

func (t *Time) MarshalJSON() ([]byte, error) {
	return []byte(fmt.Sprintf("%q", t.String())), nil
}

func (t *Time) UnmarshalText(data []byte) error {
	x, er := time.ParseInLocation(fmt.Sprintf("%s", TimeFormatter), string(data), time.Local)
	*t = Time(x)
	return er
}

func (t *Time) MarshalText() ([]byte, error) {
	return []byte(fmt.Sprintf("%s", t.String())), nil
}

func (t Time) Time() time.Time {
	return time.Time(t)
}

func (t Time) TimePtr() *time.Time {
	tt := time.Time(t)
	if !tt.IsZero() {
		return &tt
	} else {
		return nil
	}
}

func TimeToXTime(date time.Time) Time {
	t := date.Format(TimeFormatter)
	x, _ := time.ParseInLocation(fmt.Sprintf("%s", TimeFormatter), t, time.Local)
	d := Time(x)
	return d
}

func SafeTime(str *string) Time {
	if str == nil || len(*str) < 1 {
		return Time{}
	}
	x, er := time.ParseInLocation(fmt.Sprintf("%s", TimeFormatter), *str, time.Local)
	if er != nil {
		log.Debugf("parse time failed, layout=%s, using the zero time", TimeFormatter)
	}
	return Time(x)
}

func SafeDate(str *string) Date {
	if str == nil || len(*str) < 1 {
		return Date{}
	}

	x, er := time.ParseInLocation(fmt.Sprintf("%s", DateFormatter), *str, time.Local)
	if er != nil {
		log.Debugf("parse date failed, layout=%s, using the zero date", DateFormatter)
	}
	return Date(x)
}
