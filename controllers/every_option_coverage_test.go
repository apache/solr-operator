/*
 * Licensed to the Apache Software Foundation (ASF) under one or more
 * contributor license agreements.  See the NOTICE file distributed with
 * this work for additional information regarding copyright ownership.
 * The ASF licenses this file to You under the Apache License, Version 2.0
 * (the "License"); you may not use this file except in compliance with
 * the License.  You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

package controllers

import (
	"reflect"
	"sort"
	"testing"

	solrv1beta1 "github.com/apache/solr-operator/api/v1beta1"
)

// The no repeated Updates specs only find a default that the operator fights if one of the every-option fixtures uses
// the option that leads to it. This checks that the fixtures, between them, set every field of the SolrCloud and
// SolrPrometheusExporter specs, so that adding an option to the CRDs requires adding it to a fixture.
//
// It walks into the solr-operator API types. Fields of other types, such as a corev1.Probe, only have to be set,
// since checking every field of every Kubernetes type would require fixtures that cannot be valid all at once.
// The fixtures instead use values for those that leave out what Kubernetes defaults, see every_option_fixtures_test.go.
func TestEveryOptionFixturesSetEveryOption(t *testing.T) {
	var solrClouds []reflect.Value
	for _, spec := range everyOptionSolrClouds() {
		solrClouds = append(solrClouds, reflect.ValueOf(spec))
	}
	for _, unset := range fieldsUnsetInAll(solrClouds, "SolrCloud.spec") {
		t.Errorf("No every-option SolrCloud fixture sets %s, add it to one in every_option_fixtures_test.go", unset)
	}

	var exporters []reflect.Value
	for _, spec := range everyOptionExporters() {
		exporters = append(exporters, reflect.ValueOf(spec))
	}
	for _, unset := range fieldsUnsetInAll(exporters, "SolrPrometheusExporter.spec") {
		t.Errorf("No every-option SolrPrometheusExporter fixture sets %s, add it to one in every_option_fixtures_test.go", unset)
	}
}

var solrOperatorAPIPackage = reflect.TypeOf(solrv1beta1.SolrCloudSpec{}).PkgPath()

// fieldsUnsetInAll returns the paths of the fields, using their JSON names, that are not set in any of the given values
func fieldsUnsetInAll(values []reflect.Value, path string) []string {
	all := map[string]bool{}
	set := map[string]bool{}
	for _, value := range values {
		collectFields(value, path, all, set)
	}
	var unset []string
	for field := range all {
		if !set[field] {
			unset = append(unset, field)
		}
	}
	sort.Strings(unset)
	return unset
}

// collectFields records every field below the given value in all, and the fields that are set in set.
// Lists record their elements' fields under "path[]", so a field counts as set if any element sets it.
func collectFields(value reflect.Value, path string, all map[string]bool, set map[string]bool) {
	fieldType := value.Type()
	switch {
	case fieldType.Kind() == reflect.Pointer && isSolrOperatorStruct(fieldType):
		if value.IsNil() {
			collectFields(reflect.Zero(fieldType.Elem()), path, all, set)
		} else {
			collectFields(value.Elem(), path, all, set)
		}
	case fieldType.Kind() == reflect.Slice && isSolrOperatorStruct(fieldType.Elem()):
		collectFields(reflect.Zero(fieldType.Elem()), path+"[]", all, set)
		for i := 0; i < value.Len(); i++ {
			collectFields(value.Index(i), path+"[]", all, set)
		}
	case fieldType.Kind() == reflect.Struct && isSolrOperatorStruct(fieldType):
		for i := 0; i < fieldType.NumField(); i++ {
			field := fieldType.Field(i)
			if !field.IsExported() {
				continue
			}
			collectFields(value.Field(i), path+"."+jsonName(field), all, set)
		}
	default:
		all[path] = true
		if !value.IsZero() {
			set[path] = true
		}
	}
}

func isSolrOperatorStruct(t reflect.Type) bool {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	return t.Kind() == reflect.Struct && t.PkgPath() == solrOperatorAPIPackage
}

func jsonName(field reflect.StructField) string {
	name := field.Tag.Get("json")
	for i, c := range name {
		if c == ',' {
			name = name[:i]
			break
		}
	}
	if name == "" || name == "-" {
		return field.Name
	}
	return name
}
