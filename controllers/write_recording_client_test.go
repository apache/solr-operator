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
	"context"
	"fmt"
	"sync"

	"sigs.k8s.io/controller-runtime/pkg/client"
)

// writeRecordingClient records every Update and Patch the reconcilers send, so tests can check that the operator
// stops writing to its resources once they match the desired state.
// The API server turns an Update that changes nothing into a no-op, without bumping the resourceVersion,
// so the requests themselves have to be recorded to catch the operator endlessly sending them.
//
// It also records every Update that did not change the object it was sent for. The operator only sends an Update
// when it thinks a field differs from what it wants, so an Update that changes nothing means that the operator's
// comparison is wrong, usually because it does not account for a default that Kubernetes fills in.
// The operator would send that same Update on every reconcile.
type writeRecordingClient struct {
	client.Client

	mu          sync.Mutex
	writes      []string
	noOpUpdates []string
}

func (c *writeRecordingClient) Update(ctx context.Context, obj client.Object, opts ...client.UpdateOption) error {
	c.record("Update", obj)
	resourceVersion := obj.GetResourceVersion()
	err := c.Client.Update(ctx, obj, opts...)
	if err == nil && obj.GetResourceVersion() == resourceVersion {
		c.mu.Lock()
		c.noOpUpdates = append(c.noOpUpdates, describeWrite("Update", obj))
		c.mu.Unlock()
	}
	return err
}

func (c *writeRecordingClient) Patch(ctx context.Context, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
	c.record("Patch", obj)
	return c.Client.Patch(ctx, obj, patch, opts...)
}

func (c *writeRecordingClient) record(verb string, obj client.Object) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.writes = append(c.writes, describeWrite(verb, obj))
}

func describeWrite(verb string, obj client.Object) string {
	return fmt.Sprintf("%s %T %s/%s", verb, obj, obj.GetNamespace(), obj.GetName())
}

// reset forgets the writes recorded so far
func (c *writeRecordingClient) reset() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.writes = nil
}

// recorded returns the writes recorded since the last reset
func (c *writeRecordingClient) recorded() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.writes...)
}

// takeNoOpUpdates returns the Updates that did not change their object, recorded since it was last called
func (c *writeRecordingClient) takeNoOpUpdates() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	noOpUpdates := c.noOpUpdates
	c.noOpUpdates = nil
	return noOpUpdates
}
