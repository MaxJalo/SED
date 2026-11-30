package store

import (
	"errors"
	"testing"
)

func TestHRIntakeIsAuthorAndExecutorOnly(t *testing.T) {
	roles := hrIntakeRoles()
	if len(roles) != 2 || roles[0] != "author" || roles[1] != "executor" {
		t.Fatalf("при заведении только автор и исполнитель, получено %v", roles)
	}
}

func TestValidateHRPersonInput(t *testing.T) {
	ok := HRPersonInput{
		FullName: "Иванов Иван", Position: "Начальник цеха",
		DepartmentCode: "D1", DepartmentName: "Цех", ManagerUserID: "mgr",
	}
	if err := validateHRPersonInput(ok); err != nil {
		t.Fatal(err)
	}
	ok.Position = ""
	if err := validateHRPersonInput(ok); !errors.Is(err, ErrInvalid) {
		t.Fatalf("должность обязательна, получено %v", err)
	}
	ok.Position = "Инженер"
	ok.ManagerUserID = ""
	if err := validateHRPersonInput(ok); !errors.Is(err, ErrInvalid) {
		t.Fatalf("руководитель обязателен, получено %v", err)
	}
}
