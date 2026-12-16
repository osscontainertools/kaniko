/*
Copyright 2018 Google LLC

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package integration

type integrationTestConfig struct {
	imageRepo               string
	dir                     string
	busyboxBaseImage        string
	alpineBaseImage         string
	onbuildBaseImage        string
	onbuildCopyImage        string
	hardlinkBaseImage       string
	extractionBaseImage     string
	hijackBaseImage         string
	malformedOCIImage       string
	mixedMediaTypeImage     string
	nvidiaOperatorBaseImage string
	mz1073BaseImage         string
	mz1113BaseImage         string
	mz1172BaseImage         string
	mz1469BaseImage         string
	mz1469SurplusBaseImage  string
	mz1713BaseImage         string
	mountedSymlinkBaseImage string
	singleManifestBaseImage string
	dockerMajorVersion      int
	dockerfilesPattern      string
}
