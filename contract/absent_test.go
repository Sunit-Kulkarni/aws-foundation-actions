package contract

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestAListIsSplitOnItsCommas(t *testing.T) {
	s := account()
	s.values["/foundation/network/zones"] = "use2-az1, use2-az2 ,use2-az3"
	s.values["/foundation/network/subnets/app"] = "subnet-only"
	network, err := ReadNetwork(t.Context(), s)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"use2-az1", "use2-az2", "use2-az3"}; !reflect.DeepEqual(network.Zones, want) {
		t.Errorf("zones = %q, want %q", network.Zones, want)
	}
	if want := []string{"subnet-only"}; !reflect.DeepEqual(network.Subnets["app"], want) {
		t.Errorf("app subnets = %q, want %q", network.Subnets["app"], want)
	}
}

// An account can be without a front door or a cluster, and can list no such
// application or database. That is told apart from a parameter that is
// missing among others.
func TestWhatAnAccountDoesntHaveIsAbsent(t *testing.T) {
	ctx, s := t.Context(), &store{values: map[string]string{"/foundation/network/environment": "staging"}}
	a, _ := NewApplication("booking")
	for what, err := range map[string]error{
		"front door":  second(ReadFrontDoor(ctx, s)),
		"cluster":     second(ReadCluster(ctx, s)),
		"database":    second(ReadDatabase(ctx, s, "appointments")),
		"application": second(a.Read(ctx, s)),
	} {
		if !errors.Is(err, ErrAbsent) {
			t.Errorf("%s: got error %v, want ErrAbsent", what, err)
		}
	}
	if _, err := ReadNetwork(ctx, s); err == nil || errors.Is(err, ErrAbsent) {
		t.Errorf("a network with one parameter: got error %v, want what is missing", err)
	}
}

func second[T any](_ T, err error) error { return err }

func TestAStoreThatFailsIsAnErrorAndNotAbsence(t *testing.T) {
	s := &store{err: errors.New("access denied")}
	_, err := ReadFrontDoor(t.Context(), s)
	if err == nil || errors.Is(err, ErrAbsent) || !strings.Contains(err.Error(), "/foundation/ingress: access denied") {
		t.Errorf("got error %v", err)
	}
}

func TestAPortThatIsNoNumberIsRefused(t *testing.T) {
	s := account()
	s.values["/foundation/database/port"] = "postgres"
	if _, err := ReadCluster(t.Context(), s); err == nil || !strings.Contains(err.Error(), `port is "postgres", not a number`) {
		t.Errorf("got error %v", err)
	}
}

// A database's name becomes part of a path. One that isn't a database's
// name is refused before anything is asked for.
func TestADatabasesNameCantLeaveItsPath(t *testing.T) {
	for _, name := range []string{"", "../../applications/booking", "a/b", "Appointments", "a-b", "*"} {
		s := account()
		if _, err := ReadDatabase(t.Context(), s, name); err == nil || len(s.asked) != 0 {
			t.Errorf("%q: got error %v, and asked for %v", name, err, s.asked)
		}
	}
}
