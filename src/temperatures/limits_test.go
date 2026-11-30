package temperatures

import (
	"os"
	"path/filepath"
	"testing"
)

func TestHwmonLimitsUseTheMatchingSensor(t *testing.T) {
	dir := t.TempDir()
	for filename, value := range map[string]string{
		"temp1_max":  "55000\n",
		"temp1_crit": "85000\n",
		"temp2_max":  "65261850\n", // NVMe sentinel
		"temp2_crit": "84850\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, filename), []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	ram := ReadHwmonTemperatureLimits(filepath.Join(dir, "temp1_input"))
	if ram == nil || ram.Max != 55 || ram.Critical != 85 {
		t.Fatalf("RAM limits = %+v", ram)
	}
	input := filepath.Join(dir, "temp2_input")
	nvme := ReadHwmonTemperatureLimits(input)
	if nvme == nil || nvme.Max != 0 || nvme.Critical != 84.85 {
		t.Fatalf("NVMe firmware limits = %+v", nvme)
	}
	samsung := storageTemperatureLimits(input, "Samsung SSD 990 PRO 2TB")
	if samsung == nil || samsung.Max != 70 || samsung.Critical != 84.85 {
		t.Fatalf("Samsung limits = %+v", samsung)
	}
	if got := ReadHwmonTemperatureLimits(filepath.Join(dir, "temp3_input")); got != nil {
		t.Fatalf("missing limits = %+v", got)
	}
}

func TestNvidiaLimitsDistinguishMarginFromHotspot(t *testing.T) {
	xml := func(temperature string) []byte {
		return []byte("<nvidia_smi_log><gpu><product_name>NVIDIA Test</product_name><temperature>" +
			temperature + "</temperature></gpu></nvidia_smi_log>")
	}
	modern := parseNvidiaTemperature(xml(`<gpu_temp>37.27 C</gpu_temp>
		<gpu_temp_max>49 C</gpu_temp_max><gpu_temp_tlimit>53 C</gpu_temp_tlimit>
		<gpu_temp_max_gpu_tlimit_threshold>0 C</gpu_temp_max_gpu_tlimit_threshold>`))
	if modern.Value != 37.27 || modern.Model != "NVIDIA Test" || modern.Limits == nil ||
		modern.Limits.Headroom == nil || *modern.Limits.Headroom != 53 || modern.Limits.Max != 0 {
		t.Fatalf("modern NVIDIA reading = %+v, limits = %+v", modern, modern.Limits)
	}
	legacy := parseNvidiaTemperature(xml(`<gpu_temp>83 C</gpu_temp>
		<gpu_temp_max_gpu_threshold>90 C</gpu_temp_max_gpu_threshold>
		<gpu_temp_slow_threshold>93 C</gpu_temp_slow_threshold>`))
	if legacy.Value != 83 || legacy.Limits == nil || legacy.Limits.Max != 90 || legacy.Limits.Headroom != nil {
		t.Fatalf("legacy NVIDIA reading = %+v, limits = %+v", legacy, legacy.Limits)
	}
}
