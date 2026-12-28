#!/usr/bin/env python3
"""Deterministic, dependency-free Xcode project generator; run from any directory."""
from pathlib import Path
import hashlib
import json
import os

ROOT = Path(__file__).resolve().parents[1]
PROJECT = ROOT / 'OurPlace.xcodeproj'
API_BASE_URL = os.environ.get('OURPLACE_API_BASE_URL', 'https://api.example.com').strip()
if not API_BASE_URL:
    API_BASE_URL = 'https://api.example.com'
PROJECT.mkdir(exist_ok=True)
objects = {}
def uid(name):
    return hashlib.sha256(name.encode()).hexdigest()[:24].upper()
def ref(name):
    return uid(name)
def add(name, value):
    objects[uid(name)] = value
    return uid(name)
def atom(value):
    return json.dumps(value, ensure_ascii=False)
def array(values):
    return '(' + ', '.join(values) + ')'
def obj(**values):
    # Conditional build setting names contain PBX syntax and must be quoted.
    return '{ ' + ' '.join(f'{atom(k) if "[" in k else k} = {v};' for k, v in values.items()) + ' }'

app_files = sorted((ROOT / 'OurPlace').glob('*.swift'))
test_files = sorted((ROOT / 'OurPlaceTests').glob('*.swift'))
ui_files = sorted((ROOT / 'OurPlaceUITests').glob('*.swift'))
for f in app_files + test_files + ui_files:
    name = f.relative_to(ROOT).as_posix()
    add(name, obj(isa='PBXFileReference', lastKnownFileType='sourcecode.swift', path=atom(name), sourceTree='SOURCE_ROOT'))
    add(name + ':build', obj(isa='PBXBuildFile', fileRef=ref(name)))
add('infoPlist', obj(isa='PBXFileReference', lastKnownFileType='text.plist.xml', path=atom('OurPlace/Info.plist'), sourceTree='SOURCE_ROOT'))
add('assets', obj(isa='PBXFileReference', lastKnownFileType='folder.assetcatalog', path=atom('OurPlace/Assets.xcassets'), sourceTree='SOURCE_ROOT'))
add('assets:build', obj(isa='PBXBuildFile', fileRef=ref('assets')))
add('appProduct', obj(isa='PBXFileReference', explicitFileType='wrapper.application', includeInIndex='0', path='OurPlace.app', sourceTree='BUILT_PRODUCTS_DIR'))
add('testProduct', obj(isa='PBXFileReference', explicitFileType='wrapper.cfbundle', includeInIndex='0', path='OurPlaceTests.xctest', sourceTree='BUILT_PRODUCTS_DIR'))
add('uiProduct', obj(isa='PBXFileReference', explicitFileType='wrapper.cfbundle', includeInIndex='0', path='OurPlaceUITests.xctest', sourceTree='BUILT_PRODUCTS_DIR'))
add('products', obj(isa='PBXGroup', children=array([ref('appProduct'), ref('testProduct'), ref('uiProduct')]), name='Products', sourceTree=atom('<group>')))
add('root', obj(isa='PBXGroup', children=array([ref(f.relative_to(ROOT).as_posix()) for f in app_files + test_files + ui_files] + [ref('infoPlist'), ref('assets'), ref('products')]), sourceTree=atom('<group>')))
for target, files, product, product_type in [('app', app_files, 'appProduct', 'com.apple.product-type.application'), ('tests', test_files, 'testProduct', 'com.apple.product-type.bundle.unit-test'), ('ui', ui_files, 'uiProduct', 'com.apple.product-type.bundle.ui-testing')]:
    add(target + ':sources', obj(isa='PBXSourcesBuildPhase', buildActionMask='2147483647', files=array([ref(f.relative_to(ROOT).as_posix() + ':build') for f in files]), runOnlyForDeploymentPostprocessing='0'))
    add(target + ':frameworks', obj(isa='PBXFrameworksBuildPhase', buildActionMask='2147483647', files='()', runOnlyForDeploymentPostprocessing='0'))
    add(target + ':resources', obj(isa='PBXResourcesBuildPhase', buildActionMask='2147483647', files=array([ref('assets:build')] if target == 'app' else []), runOnlyForDeploymentPostprocessing='0'))
    for mode in ['Debug', 'Release']:
        settings = dict(PRODUCT_NAME='$(TARGET_NAME)', PRODUCT_BUNDLE_IDENTIFIER='local.ourplace.app' + ('.tests' if target == 'tests' else '.uitests' if target == 'ui' else ''), SWIFT_VERSION='5.0', IPHONEOS_DEPLOYMENT_TARGET='17.0', TARGETED_DEVICE_FAMILY='1,2', GENERATE_INFOPLIST_FILE='YES', CODE_SIGN_STYLE='Automatic', CURRENT_PROJECT_VERSION='1', MARKETING_VERSION='2.2.0', SWIFT_OPTIMIZATION_LEVEL='-Onone' if mode == 'Debug' else '-O')
        if target == 'app':
            # Simulator-only identity for Security.framework. Device signing remains
            # controlled by unsigned.sh / the user's actual provisioning profile.
            settings['CODE_SIGN_ENTITLEMENTS[sdk=iphonesimulator*]'] = 'OurPlace/Simulator.entitlements'
            settings.update(GENERATE_INFOPLIST_FILE='NO', INFOPLIST_FILE='OurPlace/Info.plist', ASSETCATALOG_COMPILER_APPICON_NAME='AppIcon', INFOPLIST_KEY_CFBundleDisplayName='我们的空间', OURPLACE_API_BASE_URL=API_BASE_URL, INFOPLIST_KEY_APIBaseURL='$(OURPLACE_API_BASE_URL)', INFOPLIST_KEY_LSApplicationCategoryType='public.app-category.lifestyle', INFOPLIST_KEY_UILaunchScreen_Generation='YES', INFOPLIST_KEY_UIApplicationSceneManifest_Generation='YES', INFOPLIST_KEY_UIApplicationSupportsIndirectInputEvents='YES', INFOPLIST_KEY_UISupportedInterfaceOrientations='UIInterfaceOrientationPortrait UIInterfaceOrientationLandscapeLeft UIInterfaceOrientationLandscapeRight', INFOPLIST_KEY_UISupportedInterfaceOrientations_iPad='UIInterfaceOrientationPortrait UIInterfaceOrientationPortraitUpsideDown UIInterfaceOrientationLandscapeLeft UIInterfaceOrientationLandscapeRight')
        elif target == 'tests':
            settings.update(TEST_HOST='$(BUILT_PRODUCTS_DIR)/OurPlace.app/OurPlace', BUNDLE_LOADER='$(TEST_HOST)')
        else:
            settings.update(TEST_TARGET_NAME='OurPlace')
        if mode == 'Debug': settings['ENABLE_TESTABILITY'] = 'YES'
        add(target + ':' + mode, obj(isa='XCBuildConfiguration', buildSettings=obj(**{k: atom(v) for k, v in settings.items()}), name=mode))
    add(target + ':configs', obj(isa='XCConfigurationList', buildConfigurations=array([ref(target + ':Debug'), ref(target + ':Release')]), defaultConfigurationIsVisible='0', defaultConfigurationName='Release'))
    add(target, obj(isa='PBXNativeTarget', buildConfigurationList=ref(target + ':configs'), buildPhases=array([ref(target + ':sources'), ref(target + ':frameworks'), ref(target + ':resources')]), buildRules='()', dependencies=array([ref('dependency')] if target in ['tests', 'ui'] else []), name='OurPlace' if target == 'app' else 'OurPlaceTests' if target == 'tests' else 'OurPlaceUITests', productName='OurPlace' if target == 'app' else 'OurPlaceTests' if target == 'tests' else 'OurPlaceUITests', productReference=ref(product), productType=atom(product_type)))
add('proxy', obj(isa='PBXContainerItemProxy', containerPortal=ref('project'), proxyType='1', remoteGlobalIDString=ref('app'), remoteInfo='OurPlace'))
add('dependency', obj(isa='PBXTargetDependency', target=ref('app'), targetProxy=ref('proxy')))
for mode in ['Debug', 'Release']:
    settings = dict(SDKROOT='iphoneos', CLANG_ENABLE_MODULES='YES', CLANG_ENABLE_OBJC_ARC='YES', SWIFT_STRICT_CONCURRENCY='targeted', DEBUG_INFORMATION_FORMAT='dwarf' if mode == 'Debug' else 'dwarf-with-dsym')
    add('project:' + mode, obj(isa='XCBuildConfiguration', buildSettings=obj(**{k: atom(v) for k, v in settings.items()}), name=mode))
add('project:configs', obj(isa='XCConfigurationList', buildConfigurations=array([ref('project:Debug'), ref('project:Release')]), defaultConfigurationIsVisible='0', defaultConfigurationName='Release'))
add('project', obj(isa='PBXProject', attributes=obj(BuildIndependentTargetsInParallel='YES', LastUpgradeCheck='2620', TargetAttributes=obj(**{ref('ui'):obj(TestTargetID=ref('app'))})), buildConfigurationList=ref('project:configs'), compatibilityVersion=atom('Xcode 14.0'), developmentRegion='zh-Hans', hasScannedForEncodings='0', knownRegions=array([atom('zh-Hans'), 'en', 'Base']), mainGroup=ref('root'), productRefGroup=ref('products'), projectDirPath=atom(''), projectRoot=atom(''), targets=array([ref('app'), ref('tests'), ref('ui')])))
contents = '// !$*UTF8*$!\n{\n archiveVersion = 1;\n classes = {};\n objectVersion = 56;\n objects = {\n'
contents += ''.join(f'  {key} = {value};\n' for key, value in sorted(objects.items()))
contents += f' }};\n rootObject = {ref("project")};\n}}\n'
(PROJECT / 'project.pbxproj').write_text(contents)
scheme_dir = PROJECT / 'xcshareddata/xcschemes'
scheme_dir.mkdir(parents=True, exist_ok=True)
def build_ref(target, name, product):
    return f'<BuildableReference BuildableIdentifier="primary" BlueprintIdentifier="{ref(target)}" BuildableName="{product}" BlueprintName="{name}" ReferencedContainer="container:OurPlace.xcodeproj"/>'
app = build_ref('app', 'OurPlace', 'OurPlace.app')
tests = build_ref('tests', 'OurPlaceTests', 'OurPlaceTests.xctest')
ui = build_ref('ui', 'OurPlaceUITests', 'OurPlaceUITests.xctest')
(scheme_dir / 'OurPlace.xcscheme').write_text(f'''<?xml version="1.0" encoding="UTF-8"?>
<Scheme LastUpgradeVersion="2620" version="1.3">
 <BuildAction parallelizeBuildables="YES" buildImplicitDependencies="YES"><BuildActionEntries><BuildActionEntry buildForTesting="YES" buildForRunning="YES" buildForProfiling="YES" buildForArchiving="YES" buildForAnalyzing="YES">{app}</BuildActionEntry></BuildActionEntries></BuildAction>
 <TestAction buildConfiguration="Debug" selectedDebuggerIdentifier="Xcode.DebuggerFoundation.Debugger.LLDB" selectedLauncherIdentifier="Xcode.IDEFoundation.Launcher.LLDB" shouldUseLaunchSchemeArgsEnv="YES"><Testables><TestableReference skipped="NO">{tests}</TestableReference><TestableReference skipped="NO">{ui}</TestableReference></Testables></TestAction>
 <LaunchAction buildConfiguration="Debug" selectedDebuggerIdentifier="Xcode.DebuggerFoundation.Debugger.LLDB" selectedLauncherIdentifier="Xcode.IDEFoundation.Launcher.LLDB" launchStyle="0" useCustomWorkingDirectory="NO" ignoresPersistentStateOnLaunch="NO" debugDocumentVersioning="YES" debugServiceExtension="internal" allowLocationSimulation="YES"><BuildableProductRunnable runnableDebuggingMode="0">{app}</BuildableProductRunnable></LaunchAction>
 <ProfileAction buildConfiguration="Release" shouldUseLaunchSchemeArgsEnv="YES" savedToolIdentifier="" useCustomWorkingDirectory="NO" debugDocumentVersioning="YES"><BuildableProductRunnable runnableDebuggingMode="0">{app}</BuildableProductRunnable></ProfileAction>
 <AnalyzeAction buildConfiguration="Debug"/>
 <ArchiveAction buildConfiguration="Release" revealArchiveInOrganizer="YES"/>
</Scheme>
''')
print('Generated OurPlace.xcodeproj (no external packages)')
